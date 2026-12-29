# K3s 集成指南

本文档说明如何启用和使用 K3s 任务运行引擎，以及与 Docker sandbox 的对比。

## 📋 目录

- [快速开始](#快速开始)
- [两种引擎对比](#两种引擎对比)
- [K3s 安装](#k3s-安装)
- [配置说明](#配置说明)
- [使用示例](#使用示例)
- [对比测试](#对比测试)
- [故障排查](#故障排查)

---

## 🚀 快速开始

### 1. 安装 K3s（macOS）

```bash
# 安装 K3s（通过 k3d 在 Docker 中运行）
brew install k3d

# 创建单节点集群
k3d cluster create assistant-cluster --agents 0

# 验证安装
kubectl get nodes
```

### 2. 配置 Backend

编辑 `backend/.env`：

```bash
# 启用 K3s
K3S_ENABLED=true

# 其他配置使用默认值即可
K3S_NAMESPACE=default
K3S_JOB_IMAGE=python:3.13-slim
```

### 3. 重启 Backend

```bash
cd backend
make run
```

### 4. 测试

```bash
# 检查 K3s 状态
curl http://localhost:8000/api/v1/tools/k3s_status

# 运行测试任务
curl -X POST http://localhost:8000/api/v1/tools/k3s_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "/path/to/your/code",
    "command": ["python", "test.py"]
  }'
```

---

## 🔄 两种引擎对比

| 特性 | Docker Sandbox | K3s Job |
|------|---------------|---------|
| **部署方式** | 单容器，运行后销毁 | Kubernetes Job，支持编排 |
| **启动速度** | 快（秒级） | 中等（需要调度） |
| **资源限制** | Docker cgroups | Kubernetes ResourceQuota |
| **日志收集** | stdout/stderr 截断 | 持久化到 K8s，可用 kubectl logs |
| **失败重试** | 无 | 支持 backoffLimit |
| **监控** | 内存历史记录 | Prometheus/Grafana 集成 |
| **网络隔离** | 完全断网 | 可配置 NetworkPolicy |
| **持久化存储** | HostPath 挂载 | PV/PVC 支持 |
| **多容器协同** | 不支持 | 支持 Pod 多容器 |
| **学习成本** | 低（Docker 知识） | 中（需要懂 K8s） |
| **维护成本** | 低 | 中（需要维护集群） |
| **适用场景** | 一次性任务、快速测试 | 生产级任务、需要编排 |

**推荐策略：**
- 开发环境：优先用 Docker sandbox（简单快速）
- 生产环境：K3s（可靠性、监控、编排能力）
- 对比测试：用 `compare_run` 同时运行验证

---

## 📦 K3s 安装

### macOS / Linux（开发环境）

**方案 A：k3d（推荐，在 Docker 中运行 K3s）**

```bash
# 1. 安装 k3d
brew install k3d  # macOS
# curl -s https://raw.githubusercontent.com/k3d-io/k3d/main/install.sh | bash  # Linux

# 2. 创建集群
k3d cluster create assistant-cluster \
  --agents 0 \
  --volume "$PWD:/work@agent:0" \
  --port "8080:80@loadbalancer"

# 3. 验证
kubectl cluster-info
kubectl get nodes
```

**方案 B：K3s 原生安装（Linux）**

```bash
# 安装 K3s
curl -sfL https://get.k3s.io | sh -

# 配置 kubeconfig
sudo cp /etc/rancher/k3s/k3s.yaml ~/.kube/config
sudo chown $USER ~/.kube/config

# 验证
kubectl get nodes
```

### 生产环境

```bash
# 多节点集群安装
curl -sfL https://get.k3s.io | sh -s - server \
  --cluster-init \
  --tls-san your-domain.com

# 添加 Worker 节点
curl -sfL https://get.k3s.io | K3S_URL=https://server-ip:6443 K3S_TOKEN=xxx sh -
```

---

## ⚙️ 配置说明

### 环境变量

| 变量名 | 默认值 | 说明 |
|--------|--------|------|
| `K3S_ENABLED` | `false` | 是否启用 K3s 引擎 |
| `K3S_NAMESPACE` | `default` | Job 运行的命名空间 |
| `K3S_JOB_IMAGE` | `python:3.13-slim` | 默认容器镜像 |
| `K3S_MAX_MEMORY_GB` | `4` | 内存上限（GB） |
| `K3S_MAX_CPU_CORES` | `2` | CPU 核数上限 |
| `K3S_MAX_TIMEOUT_MINUTES` | `120` | 超时时间（分钟） |
| `K3S_JOB_TTL_SECONDS` | `3600` | Job 保留时间（秒） |
| `K3S_BACKOFF_LIMIT` | `1` | 失败重试次数 |
| `KUBECONFIG` | `~/.kube/config` | kubeconfig 文件路径 |

### RBAC 权限

如果 Backend 运行在 K3s Pod 内，需要配置 ServiceAccount：

```yaml
# deploy/k8s/rbac.yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: assistant-sa
  namespace: default
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: job-manager
  namespace: default
rules:
- apiGroups: ["batch"]
  resources: ["jobs"]
  verbs: ["create", "get", "list", "delete"]
- apiGroups: [""]
  resources: ["pods", "pods/log"]
  verbs: ["get", "list"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: assistant-job-manager
  namespace: default
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: job-manager
subjects:
- kind: ServiceAccount
  name: assistant-sa
  namespace: default
```

应用配置：

```bash
kubectl apply -f deploy/k8s/rbac.yaml
```

---

## 📝 使用示例

### 1. 检查状态

```bash
# 通过 API
curl http://localhost:8000/api/v1/tools/k3s_status

# 通过 MCP 工具
{
  "tool": "k3s_status"
}
```

**响应示例：**

```json
{
  "available": true,
  "enabled": true,
  "namespace": "default",
  "image": "python:3.13-slim",
  "server_url": "https://127.0.0.1:6443",
  "detail": "K3s v1.28.5+k3s1 就绪"
}
```

### 2. 运行任务

```bash
# Docker sandbox 方式
curl -X POST http://localhost:8000/api/v1/tools/sandbox_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "/Users/akd/Documents/backtest",
    "command": ["python", "backtest.py", "--symbol=AAPL"],
    "memory_gb": 2,
    "timeout_minutes": 30
  }'

# K3s 方式（参数完全相同）
curl -X POST http://localhost:8000/api/v1/tools/k3s_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "/Users/akd/Documents/backtest",
    "command": ["python", "backtest.py", "--symbol=AAPL"],
    "memory_gb": 2,
    "timeout_minutes": 30
  }'
```

### 3. 对比运行

同时用两种引擎运行相同任务：

```bash
curl -X POST http://localhost:8000/api/v1/tools/compare_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "/Users/akd/Documents/backtest",
    "command": ["python", "backtest.py"],
    "memory_gb": 1,
    "timeout_minutes": 10
  }'
```

**响应示例：**

```json
{
  "docker_result": {
    "run_id": "sbx-20240101120000-123456",
    "status": "completed",
    "exit_code": 0,
    "duration_ms": 5230
  },
  "k3s_result": {
    "run_id": "k3s-20240101120000-123456",
    "job_name": "job-k3s-20240101120000-123456",
    "status": "completed",
    "exit_code": 0,
    "duration_ms": 6180
  },
  "winner": "docker (更快)",
  "comparison": "状态: Docker=completed, K3s=completed\n耗时: Docker=5230ms, K3s=6180ms (差异 +18.2%)\n退出码: 一致 (0)"
}
```

### 4. 查看统计

```bash
# 查看双引擎历史统计
curl http://localhost:8000/api/v1/tools/compare_stats
```

**响应示例：**

```json
{
  "docker": {
    "total_runs": 25,
    "success_count": 23,
    "failure_count": 1,
    "timeout_count": 1,
    "success_rate": 0.92,
    "avg_duration_ms": 4850,
    "last_run_status": "completed"
  },
  "k3s": {
    "total_runs": 20,
    "success_count": 19,
    "failure_count": 1,
    "timeout_count": 0,
    "success_rate": 0.95,
    "avg_duration_ms": 5420,
    "last_run_status": "completed"
  }
}
```

---

## 🧪 对比测试

### 测试脚本

创建 `test_compare.sh`：

```bash
#!/bin/bash

echo "=== 双引擎对比测试 ==="

# 测试 1: 简单任务
echo -e "\n[测试 1] 简单 Python 任务"
curl -s -X POST http://localhost:8000/api/v1/tools/compare_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "'$PWD'/test",
    "command": ["python", "-c", "print(\"Hello\")"]
  }' | jq '.winner, .comparison'

# 测试 2: CPU 密集型
echo -e "\n[测试 2] CPU 密集型任务"
curl -s -X POST http://localhost:8000/api/v1/tools/compare_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "'$PWD'/test",
    "command": ["python", "-c", "sum(range(10000000))"],
    "cpu": 2
  }' | jq '.winner, .comparison'

# 测试 3: 内存密集型
echo -e "\n[测试 3] 内存密集型任务"
curl -s -X POST http://localhost:8000/api/v1/tools/compare_run \
  -H "Content-Type: application/json" \
  -d '{
    "work_dir": "'$PWD'/test",
    "command": ["python", "-c", "data = [i for i in range(1000000)]"],
    "memory_gb": 2
  }' | jq '.winner, .comparison'

# 查看统计
echo -e "\n[统计] 累计对比"
curl -s http://localhost:8000/api/v1/tools/compare_stats | jq
```

运行测试：

```bash
chmod +x test_compare.sh
./test_compare.sh
```

---

## 🔍 故障排查

### 问题 1: "K3s 客户端创建失败"

**原因：** kubeconfig 文件不存在或配置错误

**解决：**

```bash
# 检查 kubeconfig
ls -la ~/.kube/config

# k3d 重新导出配置
k3d kubeconfig merge assistant-cluster --kubeconfig-merge-default

# 或设置环境变量
export KUBECONFIG=~/.kube/config
```

### 问题 2: "无法连接 K3s API Server"

**原因：** K3s 未启动或网络不通

**解决：**

```bash
# 检查集群状态
kubectl cluster-info

# k3d 重启集群
k3d cluster stop assistant-cluster
k3d cluster start assistant-cluster

# 原生 K3s 重启服务
sudo systemctl restart k3s
```

### 问题 3: "Job 一直处于 Pending"

**原因：** 镜像不存在或资源不足

**解决：**

```bash
# 查看 Job 状态
kubectl get jobs -n default

# 查看 Pod 详情
kubectl describe pod <pod-name> -n default

# 拉取镜像
docker pull python:3.13-slim

# k3d 导入镜像
k3d image import python:3.13-slim -c assistant-cluster
```

### 问题 4: "work_dir 挂载失败"

**原因：** HostPath 路径不正确或权限问题

**解决：**

```bash
# 确保路径存在
ls -la /path/to/work_dir

# k3d 需要在创建集群时挂载
k3d cluster delete assistant-cluster
k3d cluster create assistant-cluster \
  --volume "$PWD:/work@agent:0"
```

### 问题 5: "权限不足（RBAC）"

**原因：** ServiceAccount 没有权限

**解决：**

```bash
# 应用 RBAC 配置
kubectl apply -f deploy/k8s/rbac.yaml

# 检查权限
kubectl auth can-i create jobs --as=system:serviceaccount:default:assistant-sa
```

---

## 📊 性能调优

### 1. 资源限制优化

```bash
# .env 配置
K3S_MAX_MEMORY_GB=8      # 根据节点资源调整
K3S_MAX_CPU_CORES=4      # 根据节点资源调整
K3S_BACKOFF_LIMIT=2      # 增加重试次数
```

### 2. 镜像预拉取

```bash
# 创建 DaemonSet 预拉取镜像
kubectl apply -f - <<EOF
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: image-prepull
spec:
  selector:
    matchLabels:
      name: image-prepull
  template:
    metadata:
      labels:
        name: image-prepull
    spec:
      initContainers:
      - name: prepull
        image: python:3.13-slim
        command: ["sh", "-c", "echo Done"]
      containers:
      - name: pause
        image: gcr.io/google_containers/pause
EOF
```

### 3. TTL 控制器

```bash
# 自动清理完成的 Job
K3S_JOB_TTL_SECONDS=600  # 10分钟后自动删除
```

---

## 🎯 最佳实践

1. **开发阶段**：用 Docker sandbox 快速迭代
2. **预生产**：用 `compare_run` 验证 K3s 稳定性
3. **生产环境**：切换到 K3s，配置监控告警
4. **定期检查**：用 `compare_stats` 查看双引擎表现
5. **渐进迁移**：保留 Docker sandbox 作为降级方案

---

## 📚 相关文档

- [Kubernetes 官方文档](https://kubernetes.io/docs/)
- [K3s 官方文档](https://docs.k3s.io/)
- [k3d 文档](https://k3d.io/)
- [Backend Sandbox 实现](../pkg/tool/sandbox.go)
- [K3s 集成实现](../pkg/tool/k3s.go)

---

**最后更新：** 2024-01-20
