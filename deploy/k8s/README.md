# Kubernetes 部署指南

本文档说明如何将 Assistant 项目部署到 Kubernetes 集群。

## 📋 目录结构

```
deploy/k8s/
├── namespace.yaml              # 命名空间
├── configmap.yaml             # 配置（非敏感）
├── secret.yaml                # 密钥（敏感信息）
├── backend-deployment.yaml    # 后端部署
├── backend-task-runner-rbac.yaml # 后端任务运行器的最小权限 RBAC
├── backend-service.yaml       # 后端服务
├── frontend-deployment.yaml   # 前端部署
├── frontend-service.yaml      # 前端服务（NodePort 30080）
├── deploy.sh                  # 一键部署脚本
└── README.md                  # 本文档
```

---

## 🚀 快速开始

### 方式一：一键部署到远程集群（推荐）

在本地执行，会自动上传代码到服务器并部署：

```bash
cd backend
make k8s-deploy
```

### 方式二：本地构建并部署

在服务器上执行，直接构建镜像并部署：

```bash
cd backend
make k8s-deploy-local
```

### 方式三：分步部署

```bash
# 1. 生成 Secret（首次部署）
cd backend
make k8s-secret

# 2. 构建镜像
make k8s-build

# 3. 应用配置
make k8s-apply

# 4. 查看状态
make k8s-status
```

---

## ⚙️ 配置说明

部署脚本会先应用任务运行器 RBAC。后端使用 `assistant-backend` ServiceAccount，在 `assistant` 命名空间创建和管理代码 ConfigMap、一次性 Job、持续服务 Deployment、Pod 日志和 NetworkPolicy。请勿移除对应的 Role/RoleBinding，否则任务预检、运行、停止和日志读取会失败。

任务容器的 NetworkPolicy 需要集群 CNI 支持并启用网络策略执行。一次性 Job 默认禁止所有出站连接；持续服务目前只允许 DNS 与公网 HTTP/HTTPS。该规则不支持域名白名单或凭据注入，因此需要认证的行情源暂不能直接安全接入。后端配置启用 `K3S_ENABLED=true`，持续 Python 服务才会被创建为 K3s Deployment。

### 1. 修改 Secret（必需）

编辑 `deploy/k8s/secret.yaml`，填入实际的密钥：

```yaml
stringData:
  POSTGRES_PASSWORD: "your-actual-password"
  LLM_API_KEY: "your-llm-api-key"
  LLM_BASE_URL: "https://api.openai.com/v1"
  LLM_MODEL: "gpt-4"
  # ... 其他密钥
```

**或者从 .env 文件自动生成：**

```bash
cd backend
make k8s-secret
```

### 2. 修改 ConfigMap（可选）

如需调整配置，编辑 `deploy/k8s/configmap.yaml`：

```yaml
data:
  PORT: "8000"
  KNOWLEDGE_ENABLED: "true"
  # ... 其他配置
```

### 3. 修改数据库连接

如果使用外部数据库，修改 `secret.yaml` 中的 `DATABASE_URL`：

```yaml
DATABASE_URL: "postgres://user:password@external-db-host:5432/assistant"
```

---

## 🌐 访问应用

部署完成后，通过以下地址访问：

```
http://113.44.70.194:30080
```

**说明：**
- Frontend 通过 NodePort 30080 暴露
- Backend 通过 ClusterIP 在集群内部访问
- Frontend 的 Nginx 会代理 `/api` 请求到 Backend

---

## 📊 管理命令

### 查看状态
```bash
make k8s-status
```

### 查看日志
```bash
# 后端日志
make k8s-logs

# 前端日志
kubectl logs -f -l app=assistant-frontend -n assistant
```

### 重启应用
```bash
make k8s-restart
```

### 更新部署
```bash
# 修改代码后重新部署
make k8s-deploy
```

### 删除部署
```bash
make k8s-delete
```

### 手动操作
```bash
# 进入 Pod
kubectl exec -it -n assistant deployment/assistant-backend -- sh

# 查看详细信息
kubectl describe pod -n assistant -l app=assistant-backend

# 查看事件
kubectl get events -n assistant --sort-by='.lastTimestamp'
```

---

## 🔧 高级配置

### 1. 调整资源限制

编辑 Deployment 文件中的 resources：

```yaml
resources:
  requests:
    memory: "256Mi"
    cpu: "100m"
  limits:
    memory: "1Gi"
    cpu: "1000m"
```

### 2. 副本数量

修改 Deployment 中的 replicas：

```yaml
spec:
  replicas: 2  # 增加副本数
```

### 3. 健康检查

调整 livenessProbe 和 readinessProbe：

```yaml
livenessProbe:
  httpGet:
    path: /health
    port: 8000
  initialDelaySeconds: 30
  periodSeconds: 10
```

### 4. 节点选择器

如果想在特定节点运行，修改 nodeSelector：

```yaml
nodeSelector:
  node-role.kubernetes.io/worker: "true"
```

---

## 🐛 故障排查

### Pod 无法启动

```bash
# 查看 Pod 状态
kubectl get pods -n assistant

# 查看详细信息
kubectl describe pod <pod-name> -n assistant

# 查看日志
kubectl logs <pod-name> -n assistant
```

### 镜像拉取失败

如果镜像在本地构建，确保 `imagePullPolicy: IfNotPresent`：

```yaml
spec:
  containers:
  - name: backend
    imagePullPolicy: IfNotPresent  # 使用本地镜像
```

### 数据库连接失败

检查 Secret 中的 `DATABASE_URL` 是否正确：

```bash
kubectl get secret assistant-secret -n assistant -o yaml
```

### 服务无法访问

```bash
# 检查 Service
kubectl get svc -n assistant

# 检查端口是否开放
curl http://113.44.70.194:30080

# 检查防火墙/安全组是否开放 30080 端口
```

---

## 📝 部署清单

首次部署前的检查清单：

- [ ] 修改 `secret.yaml`，填入实际密钥
- [ ] 确认数据库连接配置正确
- [ ] 检查 ConfigMap 中的配置参数
- [ ] 确保服务器有足够资源（内存、CPU）
- [ ] 确保 Docker 镜像可以构建成功
- [ ] 确保服务器防火墙/安全组开放 30080 端口
- [ ] 备份现有数据（如果有）

---

## 🔄 更新流程

### 更新代码
```bash
# 1. 本地修改代码
# 2. 提交到 Git（可选）
git commit -am "feat: 更新功能"

# 3. 重新部署
cd backend
make k8s-deploy
```

### 更新配置
```bash
# 1. 修改 configmap.yaml 或 secret.yaml
vim ../deploy/k8s/configmap.yaml

# 2. 应用配置
kubectl apply -f ../deploy/k8s/configmap.yaml

# 3. 重启应用
make k8s-restart
```

---

## 📌 注意事项

1. **节点调度**：当前配置强制所有 Pod 调度到主节点（避免跨节点网络问题）
2. **数据持久化**：当前未配置 PersistentVolume，重启 Pod 会丢失本地数据
3. **数据库**：建议使用外部 PostgreSQL，不要在容器内运行生产数据库
4. **密钥管理**：`secret.yaml` 包含敏感信息，不要提交到 Git
5. **镜像标签**：生产环境建议使用具体版本标签，而非 `latest`

---

## 🆘 获取帮助

```bash
# 查看所有 K8s 相关命令
cd backend
make help | grep k8s
```

---

**最后更新**: 2026-12-26
