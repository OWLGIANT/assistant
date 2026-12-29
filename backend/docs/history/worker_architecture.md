# Worker 架构设计

## 概述

Worker 是后台任务执行引擎，负责轮询数据库中的 pending 任务并执行。

---

## 架构图

```
┌─────────────────────────────────────────────┐
│           HTTP API Server                    │
│  (接收任务提交，INSERT INTO tasks)           │
└─────────────────┬───────────────────────────┘
                  │
                  ↓
┌─────────────────────────────────────────────┐
│          PostgreSQL Database                 │
│     background_tasks 表                      │
│  (pending, running, completed, failed)      │
└─────────────────┬───────────────────────────┘
                  ↓
┌─────────────────────────────────────────────┐
│            Worker Pool                       │
│  ┌────────────┐  ┌────────────┐             │
│  │  Worker 1  │  │  Worker 2  │  ...        │
│  └────────────┘  └────────────┘             │
│       ↓               ↓                      │
│  ┌────────────────────────────┐             │
│  │   Task Executors           │             │
│  │  - SandboxExecutor         │             │
│  │  - K3sExecutor             │             │
│  │  - DataAnalysisExecutor    │             │
│  │  - ...                     │             │
│  └────────────────────────────┘             │
└─────────────────────────────────────────────┘
```

---

## Worker 工作流程

```
1. Worker 启动
   ↓
2. 轮询查询 pending 任务（按优先级和创建时间排序）
   SELECT * FROM background_tasks 
   WHERE status = 'pending' 
   ORDER BY priority DESC, created_at ASC 
   LIMIT 1
   ↓
3. 获取到任务后，更新状态为 running
   UPDATE background_tasks 
   SET status = 'running', worker_id = 'worker-1', started_at = NOW()
   WHERE id = ?
   ↓
4. 根据任务类型选择 Executor
   switch task.Type {
   case "sandbox_run": SandboxExecutor
   case "k3s_run": K3sExecutor
   case "data_analysis": DataAnalysisExecutor
   ...
   }
   ↓
5. 执行任务
   result, err := executor.Execute(ctx, task.Input)
   ↓
6. 更新任务状态和结果
   if err != nil {
       UPDATE ... SET status = 'failed', error = ?
   } else {
       UPDATE ... SET status = 'completed', output = ?
   }
   ↓
7. 回到步骤 2，继续轮询
```

---

## 目录结构

```
backend/
├── pkg/
│   └── worker/
│       ├── worker.go           # Worker 主逻辑
│       ├── executor.go         # Executor 接口定义
│       ├── executors/
│       │   ├── sandbox.go      # SandboxExecutor
│       │   ├── k3s.go          # K3sExecutor
│       │   ├── data_analysis.go
│       │   ├── data_import.go
│       │   ├── data_export.go
│       │   ├── document_process.go
│       │   ├── knowledge_index.go
│       │   ├── scheduled_report.go
│       │   ├── data_sync.go
│       │   ├── load_test.go
│       │   └── api_test.go
│       └── pool.go             # Worker Pool 管理
```

---

## 核心组件设计

### 1. Worker 接口

```go
// Worker 后台任务执行器
type Worker struct {
    id         string
    store      *store.Store
    executors  map[models.TaskType]Executor
    pollInterval time.Duration
    maxRetries int
}

func (w *Worker) Start(ctx context.Context) error {
    ticker := time.NewTicker(w.pollInterval)
    defer ticker.Stop()
    
    for {
        select {
        case <-ticker.C:
            w.processPendingTasks(ctx)
        case <-ctx.Done():
            return ctx.Err()
        }
    }
}

func (w *Worker) processPendingTasks(ctx context.Context) {
    // 1. 获取 pending 任务
    task, err := w.store.FetchNextPendingTask()
    if err != nil || task == nil {
        return
    }
    
    // 2. 更新状态为 running
    w.store.UpdateTaskStatus(task.ID, models.TaskStatusRunning, w.id)
    
    // 3. 执行任务
    w.executeTask(ctx, task)
}

func (w *Worker) executeTask(ctx context.Context, task *models.BackgroundTask) {
    executor, ok := w.executors[task.Type]
    if !ok {
        w.failTask(task, "未实现的任务类型")
        return
    }
    
    // 执行任务
    result, err := executor.Execute(ctx, task.Input)
    
    if err != nil {
        w.handleTaskFailure(task, err)
    } else {
        w.completeTask(task, result)
    }
}
```

---

### 2. Executor 接口

```go
// Executor 任务执行器接口
type Executor interface {
    Execute(ctx context.Context, input map[string]interface{}) (output map[string]interface{}, err error)
}
```

---

### 3. SandboxExecutor 实现

```go
// SandboxExecutor Docker 沙箱执行器
type SandboxExecutor struct {
    // 复用现有的 sandbox.go 实现
}

func (e *SandboxExecutor) Execute(ctx context.Context, input map[string]interface{}) (map[string]interface{}, error) {
    // 1. 解析 input
    command := input["command"].(string)
    workDir := input["work_dir"].(map[string]interface{})
    memoryGB := input["memory_gb"].(float64)
    
    // 2. 调用现有的 sandbox.RunSandbox
    result := tool.RunSandbox(ctx, command, workDir, memoryGB, ...)
    
    // 3. 返回结果
    return map[string]interface{}{
        "status":      result.Status,
        "stdout":      result.Stdout,
        "stderr":      result.Stderr,
        "exit_code":   result.ExitCode,
        "duration_ms": result.DurationMs,
    }, nil
}
```

---

### 4. Worker Pool

```go
// WorkerPool Worker 池
type WorkerPool struct {
    workers []*Worker
    store   *store.Store
}

func NewWorkerPool(store *store.Store, numWorkers int) *WorkerPool {
    pool := &WorkerPool{
        workers: make([]*Worker, numWorkers),
        store:   store,
    }
    
    for i := 0; i < numWorkers; i++ {
        pool.workers[i] = NewWorker(fmt.Sprintf("worker-%d", i), store)
    }
    
    return pool
}

func (p *WorkerPool) Start(ctx context.Context) error {
    var wg sync.WaitGroup
    
    for _, worker := range p.workers {
        wg.Add(1)
        go func(w *Worker) {
            defer wg.Done()
            w.Start(ctx)
        }(worker)
    }
    
    wg.Wait()
    return nil
}
```

---

## 配置参数

```go
// Worker 配置
type WorkerConfig struct {
    NumWorkers   int           // Worker 数量（默认：CPU 核数）
    PollInterval time.Duration // 轮询间隔（默认：5 秒）
    MaxRetries   int           // 最大重试次数（默认：3）
    Timeout      time.Duration // 任务超时时间（默认：1 小时）
}
```

---

## 失败重试策略

```go
func (w *Worker) handleTaskFailure(task *models.BackgroundTask, err error) {
    task.RetryCount++
    
    if task.RetryCount < task.MaxRetries {
        // 重置为 pending，稍后重试
        w.store.UpdateTaskStatus(task.ID, models.TaskStatusPending, "")
        w.store.UpdateTaskError(task.ID, err.Error())
    } else {
        // 达到最大重试次数，标记为失败
        w.store.UpdateTaskStatus(task.ID, models.TaskStatusFailed, "")
        w.store.UpdateTaskError(task.ID, fmt.Sprintf("重试 %d 次后失败: %s", task.RetryCount, err))
    }
}
```

---

## 优先级处理

任务按以下顺序执行：
1. 优先级高的先执行（priority 值越小越高）
2. 同优先级按创建时间排序（先创建先执行）

```sql
SELECT * FROM background_tasks 
WHERE status = 'pending' AND deleted_at IS NULL
ORDER BY priority ASC, created_at ASC 
LIMIT 1
FOR UPDATE SKIP LOCKED  -- 避免多个 Worker 获取同一任务
```

---

## 并发控制

使用 PostgreSQL 的行锁防止多个 Worker 获取同一任务：

```sql
-- Worker 获取任务时
BEGIN;
SELECT * FROM background_tasks 
WHERE status = 'pending' 
ORDER BY priority ASC, created_at ASC 
LIMIT 1
FOR UPDATE SKIP LOCKED;

UPDATE background_tasks 
SET status = 'running', worker_id = ?, started_at = NOW()
WHERE id = ?;
COMMIT;
```

---

## 监控指标

Worker 应该记录以下指标：

1. **任务吞吐量**
   - 每分钟处理任务数
   - 每种类型任务的处理速度

2. **任务状态**
   - pending 任务数量
   - running 任务数量
   - 平均等待时间

3. **失败率**
   - 各类型任务失败率
   - 重试成功率

4. **Worker 健康**
   - Worker 存活状态
   - 每个 Worker 的负载

---

## 部署方式

### 方式 1：与 API Server 同进程（推荐）

```go
// main.go
func main() {
    // 启动 HTTP Server
    go startHTTPServer()
    
    // 启动 Worker Pool
    workerPool := worker.NewWorkerPool(store, runtime.NumCPU())
    workerPool.Start(context.Background())
}
```

**优点**：
- 部署简单
- 无需额外进程管理
- 适合中小规模

---

### 方式 2：独立进程

```bash
# 启动 API Server
./assistant server

# 启动 Worker（独立进程）
./assistant worker --num-workers=4
```

**优点**：
- API 和 Worker 独立扩展
- Worker 崩溃不影响 API
- 适合大规模部署

---

## 超时处理

```go
func (w *Worker) executeTask(ctx context.Context, task *models.BackgroundTask) {
    // 设置超时
    timeout := time.Duration(task.Input["timeout_minutes"].(float64)) * time.Minute
    ctx, cancel := context.WithTimeout(ctx, timeout)
    defer cancel()
    
    result, err := executor.Execute(ctx, task.Input)
    
    if ctx.Err() == context.DeadlineExceeded {
        w.store.UpdateTaskStatus(task.ID, models.TaskStatusTimeout, "")
    }
}
```

---

## 日志记录

```go
func (w *Worker) executeTask(ctx context.Context, task *models.BackgroundTask) {
    log.Info("开始执行任务",
        "task_id", task.ID,
        "type", task.Type,
        "worker_id", w.id)
    
    start := time.Now()
    result, err := executor.Execute(ctx, task.Input)
    duration := time.Since(start)
    
    if err != nil {
        log.Error("任务执行失败",
            "task_id", task.ID,
            "error", err,
            "duration", duration)
    } else {
        log.Info("任务执行成功",
            "task_id", task.ID,
            "duration", duration)
    }
}
```

---

## 下一步

现在设计完成，准备开始实现：

1. ✅ 数据库迁移
2. ✅ Models 定义
3. ✅ API 设计
4. ✅ Worker 架构设计
5. ⏳ Store 层实现
6. ⏳ Service 层实现
7. ⏳ Worker 实现
8. ⏳ API Handler 实现
9. ⏳ 前端页面

**需要我开始实现 Store 层吗？** 👇
