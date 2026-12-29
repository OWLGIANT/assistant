# Sandbox 扩展方案

## 推荐任务生命周期（当前应用）

短任务与周期任务应共用代码草稿和执行记录，但分开执行语义：

1. 对话/表单把自然语言需求交给模型，得到可编辑的 Python 代码草稿。
2. 对草稿执行 sandbox 预检，保留退出码、stdout、stderr；代码变更后预检作废。
3. 预检通过且用户确认后进入持久化任务队列。
4. worker 对短任务运行一次性容器；Cron 父任务由 worker 按计划创建新的执行记录。
5. UI 展示草稿、验证结果、每次运行状态与日志，允许取消、重试、停用周期计划。

OpenHands 把 agent / event stream / runtime 分层，Docker 与 Kubernetes runtime 执行命令并返回 observation；E2B 的 sandbox SDK也把环境创建、命令执行、状态/暂停恢复作为不同生命周期操作。这个项目可以沿用“agent 生成计划与代码、执行器负责隔离运行、任务库记录状态”的边界，不需要把 K3s Job 当成常驻 agent。

当前 K3s 执行器仍有生产化缺口：它把 API 进程的宿主机目录作为 `HostPath` 挂载，Pod 若被调度到其他节点就不能可靠访问同一份任务代码；K3s 的网络默认策略也与 Docker 的 `--network none` 不一致。长期行情播报如果要请求行情 API，需要明确的出站网络策略和凭证代理；不要把凭证放进模型生成的脚本或宽权限 Pod。周期播报可先用 Cron 触发一次性 Pod，每次运行拉取数据、生成摘要并写入可观察的输出；需要持续 WebSocket/常驻策略时应另建 Deployment / Job controller，不要复用一次性 Job。

参考：
- OpenHands runtime 概念与 SDK：<https://github.com/All-Hands-AI/OpenHands>
- E2B sandbox 生命周期与持久化：<https://github.com/e2b-dev/E2B>
- Daytona sandbox / process / filesystem SDK（其旧仓库已归档，评估时注意维护状态）：<https://github.com/daytonaio/daytona>

## 当前实现

- 同步执行：HTTP 请求直接启动 Docker 容器
- 单机：所有任务在一台机器上运行
- 适用场景：小规模、低并发（< 10 并发任务）

---

## 阶段 1：任务队列 + Worker Pool（中等规模）

### 架构

```
用户请求 → API（立即返回 task_id）
            ↓
        任务队列（Redis）
            ↓
    Worker Pool（多个 goroutine）
            ↓
      Docker 容器（本地）
```

### 改动

1. **添加任务队列**：
   ```go
   // pkg/queue/task_queue.go
   type TaskQueue interface {
       Enqueue(task *SandboxTask) (taskID string, err error)
       GetStatus(taskID string) (*TaskStatus, error)
       GetResult(taskID string) (*SandboxRunStatus, error)
   }
   
   // 使用 Redis 实现
   type RedisQueue struct {
       client *redis.Client
   }
   ```

2. **异步 Handler**：
   ```go
   Handler: func(ctx context.Context, args map[string]interface{}) string {
       // 旧：同步执行
       // result := runInSandbox(ctx, a)
       
       // 新：入队返回 task_id
       taskID, err := queue.Enqueue(&SandboxTask{Args: a})
       return json.Marshal(map[string]string{
           "task_id": taskID,
           "status": "queued",
       })
   }
   ```

3. **Worker Pool**：
   ```go
   // cmd/worker/main.go
   func main() {
       pool := NewWorkerPool(concurrency: 10)
       pool.Start(ctx)
   }
   
   func (p *WorkerPool) processTask(task *SandboxTask) {
       result := runInSandbox(ctx, task.Args)
       queue.SetResult(task.ID, result)
   }
   ```

4. **查询结果 API**：
   ```go
   GET /api/v1/sandbox/tasks/:task_id
   {
       "task_id": "task-123",
       "status": "running|completed|failed",
       "result": {...}
   }
   ```

### 优势

- ✅ 支持高并发（请求立即返回）
- ✅ 控制并发数（Worker Pool 大小）
- ✅ 任务持久化（队列在 Redis）
- ✅ 仍然是单机 Docker，部署简单

### 限制

- ❌ 单机资源上限（一台服务器的 CPU/内存）
- ❌ 无跨节点扩展

---

## 阶段 2：Kubernetes Jobs（大规模）

### 架构

```
用户请求 → API（创建 K8s Job）
            ↓
        K8s Job Scheduler
            ↓
      Pod（分布在多个 Node）
```

### 改动

1. **K8s Job 定义**：
   ```go
   func createK8sJob(task *SandboxTask) *batchv1.Job {
       return &batchv1.Job{
           ObjectMeta: metav1.ObjectMeta{
               Name: task.ID,
           },
           Spec: batchv1.JobSpec{
               Template: corev1.PodTemplateSpec{
                   Spec: corev1.PodSpec{
                       Containers: []corev1.Container{
                           {
                               Name:  "sandbox",
                               Image: sandboxImage,
                               Command: task.Command,
                               Resources: corev1.ResourceRequirements{
                                   Limits: corev1.ResourceList{
                                       "memory": resource.MustParse(fmt.Sprintf("%gGi", task.MemoryGB)),
                                       "cpu":    resource.MustParse(fmt.Sprintf("%g", task.CPU)),
                                   },
                               },
                           },
                       },
                       RestartPolicy: corev1.RestartPolicyNever,
                   },
               },
           },
       }
   }
   ```

2. **K8s Client**：
   ```go
   import "k8s.io/client-go/kubernetes"
   
   func submitJob(ctx context.Context, job *batchv1.Job) error {
       clientset, _ := kubernetes.NewForConfig(config)
       _, err := clientset.BatchV1().Jobs("default").Create(ctx, job, metav1.CreateOptions{})
       return err
   }
   ```

3. **监听 Job 状态**：
   ```go
   watch, _ := clientset.BatchV1().Jobs("default").Watch(ctx, metav1.ListOptions{
       FieldSelector: fmt.Sprintf("metadata.name=%s", jobName),
   })
   
   for event := range watch.ResultChan() {
       job := event.Object.(*batchv1.Job)
       if job.Status.Succeeded > 0 {
           // 任务完成
       }
   }
   ```

### 优势

- ✅ 分布式：跨多台机器
- ✅ 自动调度：K8s 负责资源分配
- ✅ 弹性扩展：自动增加 Node
- ✅ 容错：自动重试、节点故障转移

### 成本

- ❌ 需要 K8s 集群（部署复杂）
- ❌ 运维成本高
- ❌ 云服务费用（EKS/GKE/AKS）

---

## 阶段 3：Serverless 容器（按需付费）

### 方案

| 服务 | 特点 |
|------|------|
| **AWS Fargate** | 按秒计费，无需管理服务器 |
| **Google Cloud Run Jobs** | 自动扩展，空闲不收费 |
| **Azure Container Instances** | 快速启动，按秒计费 |

### 改动

```go
// 使用 AWS SDK 提交 Fargate 任务
import "github.com/aws/aws-sdk-go/service/ecs"

func submitFargateTask(task *SandboxTask) error {
    svc := ecs.New(session)
    _, err := svc.RunTask(&ecs.RunTaskInput{
        Cluster:        aws.String("sandbox-cluster"),
        TaskDefinition: aws.String("sandbox-task"),
        LaunchType:     aws.String("FARGATE"),
        Overrides: &ecs.TaskOverride{
            ContainerOverrides: []*ecs.ContainerOverride{
                {
                    Name:    aws.String("sandbox"),
                    Command: aws.StringSlice(task.Command),
                },
            },
        },
    })
    return err
}
```

### 优势

- ✅ 无需管理服务器
- ✅ 自动扩展（0 → 1000+）
- ✅ 按使用量付费

### 成本

- 💰 云服务费用（比自建 K8s 可能更贵）

---

## 阶段 4：专用沙箱方案（极致性能）

### 技术选型

| 方案 | 启动速度 | 隔离性 | 复杂度 |
|------|---------|--------|--------|
| **Docker** | ~1s | 中 | 低 |
| **Firecracker** | ~125ms | 高 | 中 |
| **gVisor** | ~200ms | 高 | 中 |
| **Kata Containers** | ~300ms | 极高 | 高 |

### Firecracker 示例

```go
// 使用 Firecracker SDK
import "github.com/firecracker-microvm/firecracker-go-sdk"

func runInFirecracker(task *SandboxTask) error {
    cfg := firecracker.Config{
        SocketPath:      "/tmp/firecracker.sock",
        KernelImagePath: "/usr/local/bin/vmlinux",
        Drives: []models.Drive{
            {
                DriveID:      firecracker.String("rootfs"),
                PathOnHost:   firecracker.String("/path/to/rootfs.ext4"),
                IsRootDevice: firecracker.Bool(true),
                IsReadOnly:   firecracker.Bool(false),
            },
        },
        MachineCfg: models.MachineConfiguration{
            VcpuCount:  firecracker.Int64(task.CPU),
            MemSizeMib: firecracker.Int64(task.MemoryGB * 1024),
        },
    }
    
    ctx := context.Background()
    m, _ := firecracker.NewMachine(ctx, cfg)
    return m.Start(ctx)
}
```

### 优势

- ✅ 启动极快（< 200ms）
- ✅ 隔离性强（VM 级别）
- ✅ 资源开销小

### 成本

- ❌ 技术复杂度高
- ❌ 生态不如 Docker 成熟

---

## 推荐演进路径

```
当前（单机 Docker）
    ↓ 用户 > 100，任务 > 10/分钟
阶段 1（任务队列 + Worker Pool）
    ↓ 单机资源不足，需要扩展
阶段 2（Kubernetes Jobs）
    ↓ 追求极致性能/成本
阶段 3/4（Serverless 或 Firecracker）
```

---

## 技术选型对比

| 方案 | 并发能力 | 部署复杂度 | 运维成本 | 适用规模 |
|------|---------|-----------|---------|---------|
| **当前方案** | < 10 | ⭐ | ⭐ | 小型 |
| **队列 + Worker** | < 100 | ⭐⭐ | ⭐⭐ | 中型 |
| **K8s Jobs** | 1000+ | ⭐⭐⭐⭐ | ⭐⭐⭐⭐ | 大型 |
| **Serverless** | 无限 | ⭐⭐ | ⭐ | 任意 |
| **Firecracker** | 1000+ | ⭐⭐⭐⭐⭐ | ⭐⭐⭐⭐⭐ | 大型 |

---

## 下一步建议

### 现在（MVP 阶段）
- ✅ 保持当前 Docker 方案
- ✅ 监控任务量和响应时间

### 当出现以下信号时升级：
- 🚨 单机 CPU/内存不足
- 🚨 任务排队超过 1 分钟
- 🚨 HTTP 请求超时（同步执行太慢）

### 第一步升级（最小改动）：
1. 添加 Redis 任务队列
2. 改为异步返回 `task_id`
3. 启动 Worker Pool
4. 添加查询任务状态 API

**工作量**：约 2-3 天
**效果**：支持 100+ 并发任务
