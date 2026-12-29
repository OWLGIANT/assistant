# 后端发版流程文档

## 📋 目录

1. [架构概览](#架构概览)
2. [配置文件说明](#配置文件说明)
3. [发版流程](#发版流程)
4. [运行方式](#运行方式)
5. [常见问题](#常见问题)

---

## 🏗️ 架构概览

```
本地开发环境                      线上生产环境
┌─────────────────┐              ┌──────────────────────────┐
│ backend/        │              │ 服务器: 43.131.226.176   │
│  ├── .env       │──rsync──────>│ /root/assistant/         │
│  ├── cmd/       │              │  ├── backend/            │
│  ├── internal/  │              │  │   ├── Dockerfile       │
│  └── pkg/       │              │  │   └── ...源代码       │
│                 │              │  ├── frontend/           │
└─────────────────┘              │  ├── docker-compose.yml  │
                                 │  └── .env (线上配置)     │
                                 │                          │
                                 │ Docker 容器:             │
                                 │  ├── assistant-backend   │
                                 │  ├── assistant-frontend  │
                                 │  └── spark-kratos-db     │
                                 └──────────────────────────┘
```

---

## 📂 配置文件说明

### 1. 本地配置文件

#### `backend/.env` (本地开发环境)
```bash
# 本地开发用 SQLite
DATABASE_URL=sqlite:./assistant.db
PORT=8000

# LLM 配置
LLM_PROVIDER=openai_compatible
LLM_BASE_URL=https://cc-vibe.com/v1
LLM_MODEL=claude-sonnet-5
LLM_API_KEY=sk-...

# Embedding 配置
EMBEDDING_BASE_URL=https://api.siliconflow.cn/v1
EMBEDDING_API_KEY=pk-...
EMBEDDING_MODEL=BAAI/bge-large-zh-v1.5
```

**作用**：
- 本地开发时使用（`make backend`）
- 发版时会上传到服务器，合并到线上 `.env`

---

### 2. 线上配置文件

#### `/root/assistant/.env` (服务器上)
```bash
# 线上用 PostgreSQL（通过 Docker 网络连接）
DATABASE_URL=postgres://postgres:postgres@spark-kratos-db:5432/assistant?sslmode=disable

# 其他配置从本地 .env 合并而来
# 注意：POSTGRES_PASSWORD 由服务器保留，不会被覆盖
```

**作用**：
- Docker Compose 读取环境变量
- 传递给容器内的 Go 程序

---

### 3. Docker Compose 配置

#### `deploy/docker-compose.yml`
```yaml
services:
  backend:
    build:
      context: ./backend
      args:
        GIT_COMMIT: ${GIT_COMMIT:-unknown}
        GIT_TAG: ${GIT_TAG:-dev}
        BUILD_TIME: ${BUILD_TIME:-unknown}
    container_name: assistant-backend
    restart: unless-stopped
    networks:
      - default
      - postgres-net  # 连接到外部 PostgreSQL 网络
    environment:
      # 从 .env 文件读取
      DATABASE_URL: postgres://...
      LLM_PROVIDER: ${LLM_PROVIDER}
      # ... 其他环境变量
    ports:
      - "8000:8000"  # 由 frontend 反向代理，不直接暴露
```

**作用**：
- 定义容器如何构建和运行
- 配置网络（连接到外部 PostgreSQL 容器）
- 读取 `.env` 文件注入环境变量

---

### 4. Dockerfile

#### `backend/Dockerfile`
```dockerfile
# 构建阶段
FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG GIT_COMMIT=unknown
ARG GIT_TAG=dev
ARG BUILD_TIME=unknown
RUN go build -ldflags "-X version.GitCommit=${GIT_COMMIT}..." -o assistant ./cmd/server

# 运行阶段
FROM alpine:latest
WORKDIR /root/
COPY --from=builder /app/assistant .
EXPOSE 8000
CMD ["./assistant"]
```

**作用**：
- 多阶段构建，减小镜像体积
- 注入版本信息（Git commit、tag、构建时间）
- 生成独立的二进制文件

---

## 🚀 发版流程

### 完整流程（前后端一起发布）

```bash
# 在 backend/ 目录下执行
cd /Users/akd/Documents/GitHub/python/assistant/backend

make deploy
```

**这个命令做了什么？**

1. **同步后端代码到服务器**
   ```bash
   rsync -az --delete \
       --exclude '.env' --exclude 'bin' \
       ./ root@43.131.226.176:/root/assistant/backend/
   ```

2. **同步 Docker Compose 配置**
   ```bash
   rsync -az ../deploy/docker-compose.yml root@43.131.226.176:/root/assistant/
   ```

3. **上传本地 .env，合并到服务器**
   ```bash
   # 上传本地 .env
   rsync -az ./.env root@43.131.226.176:/root/assistant/.env.uploaded
   
   # 在服务器上合并（保留 POSTGRES_PASSWORD）
   ssh root@43.131.226.176 "cd /root/assistant && \
       grep '^POSTGRES_PASSWORD=' .env > .env.pg && \
       cat .env.uploaded > .env && \
       cat .env.pg >> .env && \
       rm .env.uploaded .env.pg"
   ```

4. **写入版本信息到 .env**
   ```bash
   echo "GIT_COMMIT=$(git rev-parse --short HEAD)" >> .env
   echo "GIT_TAG=$(git describe --tags)" >> .env
   echo "BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >> .env
   ```

5. **在服务器上构建并启动容器**
   ```bash
   ssh root@43.131.226.176 "cd /root/assistant && \
       docker compose up -d --build backend"
   ```

---

### 只发布后端

```bash
make deploy-backend
```

流程同上，但只操作 backend 容器。

---

### 只发布前端

```bash
make deploy-frontend
```

流程：
1. 同步前端代码到服务器
2. 重新构建前端容器

---

## 🏃 运行方式

### 本地运行方式

#### 方式 1：直接运行 Go 程序
```bash
cd backend/
make backend

# 实际执行：go run ./cmd/server
# 读取配置：backend/.env
# 数据库：SQLite (./assistant.db)
# 访问：http://127.0.0.1:8000
```

#### 方式 2：同时运行前后端
```bash
cd backend/
make dev

# 实际执行：同时启动 backend 和 frontend
# 前端：http://localhost:5173 (Vite 开发服务器)
# 后端：http://127.0.0.1:8000
# Vite 自动代理 /api/* 到后端
```

---

### 线上运行方式

#### 在服务器上运行的容器

```bash
# 1. 查看容器状态
docker compose ps

# 输出：
# NAME                   STATUS
# assistant-backend      Up 2 hours
# assistant-frontend     Up 2 hours

# 2. 查看后端日志
docker compose logs -f backend

# 3. 进入后端容器
docker exec -it assistant-backend sh

# 4. 重启后端
docker compose restart backend

# 5. 停止所有容器
docker compose down

# 6. 重新构建并启动
docker compose up -d --build
```

---

### 容器内部是怎么运行的？

#### 后端容器（assistant-backend）

```bash
# 容器启动时执行的命令（见 Dockerfile CMD）
./assistant

# 相当于运行编译好的 Go 二进制文件
# 配置来自环境变量（docker-compose.yml 注入）
```

**配置读取顺序**：
1. 读取环境变量（Docker Compose 传入）
2. 连接数据库：`postgres://postgres:postgres@spark-kratos-db:5432/assistant`
3. 监听端口：`8000`
4. 启动 Gin 服务器

---

## 🔍 配置文件查找指南

### 本地配置在哪？

```
backend/
├── .env           ← 本地开发配置（SQLite）
├── .env.example   ← 配置模板
└── Makefile       ← 发版命令定义
```

### 线上配置在哪？

```
服务器: root@43.131.226.176

/root/assistant/
├── backend/              ← 后端源代码（rsync 同步）
│   ├── Dockerfile
│   ├── cmd/
│   ├── internal/
│   └── pkg/
├── frontend/             ← 前端源代码
├── docker-compose.yml    ← 容器编排配置
└── .env                  ← 线上环境变量（敏感配置，不入仓库）
```

### Docker 网络配置在哪？

```bash
# 查看 Docker 网络
docker network ls

# 输出：
# NETWORK ID     NAME                     DRIVER
# abc123         spark-kratos_default     bridge   ← PostgreSQL 在这个网络
# def456         assistant_default        bridge   ← 后端和前端在这个网络

# 后端通过加入两个网络实现跨容器通信
```

---

## 🛠️ 常见操作

### 1. 查看线上日志

```bash
# 在本地执行（会 SSH 到服务器）
cd backend/
make deploy-logs

# 或者只看后端日志
make deploy-logs-backend
```

### 2. 查看容器状态

```bash
make deploy-status

# 输出类似：
# NAME                   STATUS        PORTS
# assistant-backend      Up 2 hours    8000/tcp
# assistant-frontend     Up 2 hours    0.0.0.0:8000->80/tcp
```

### 3. 修改线上配置

```bash
# 1. 修改本地 .env
vim backend/.env

# 2. 重新发布（会上传并合并配置）
make deploy-backend

# 或者直接在服务器修改
ssh root@43.131.226.176
vim /root/assistant/.env
docker compose restart backend
```

### 4. 回滚版本

```bash
# 1. 切换到旧的 Git 提交
git checkout <old-commit>

# 2. 重新发布
make deploy-backend

# 3. 回到最新代码
git checkout dev
```

### 5. 查看版本信息

```bash
# 访问后端健康检查接口
curl http://43.131.226.176:8000/health

# 输出：
# {
#   "status": "ok",
#   "version": {
#     "git_commit": "4e9b536",
#     "git_tag": "v1.2.3",
#     "build_time": "2024-12-26T12:00:00Z"
#   }
# }
```

---

## ❓ 常见问题

### Q1: 为什么有两个 .env 文件？

**A**: 
- `backend/.env` - 本地开发用（SQLite）
- `/root/assistant/.env` - 线上生产用（PostgreSQL）

发版时会合并两者，保留服务器上的敏感配置。

---

### Q2: 配置修改后需要重新发版吗？

**A**: 分情况：
- **代码修改**：需要 `make deploy-backend`
- **配置修改**：
  - 方式1：修改本地 `.env`，然后 `make deploy-backend`
  - 方式2：直接在服务器修改 `.env`，然后 `docker compose restart backend`

---

### Q3: 容器是如何连接数据库的？

**A**:
```
后端容器 (assistant-backend)
  ↓ 通过 Docker 网络 (postgres-net)
PostgreSQL 容器 (spark-kratos-db)

连接字符串：
postgres://postgres:postgres@spark-kratos-db:5432/assistant

注意：
- spark-kratos-db 是容器名（Docker DNS 解析）
- 不是 IP 地址，而是容器间通信
```

---

### Q4: 如何查看容器内部？

```bash
# 进入后端容器
ssh root@43.131.226.176
docker exec -it assistant-backend sh

# 容器内执行
ls -la           # 查看文件
./assistant      # Go 二进制文件
ps aux           # 查看进程
env              # 查看环境变量
```

---

### Q5: 发版失败怎么办？

```bash
# 1. 查看容器日志
make deploy-logs-backend

# 2. 查看容器状态
docker compose ps

# 3. 手动重启
ssh root@43.131.226.176
cd /root/assistant
docker compose restart backend

# 4. 完全重建
docker compose down
docker compose up -d --build
```

---

## 📊 流程图

### 发版流程

```
┌─────────────────┐
│ 1. 本地开发     │
│   修改代码      │
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│ 2. 提交代码     │
│   git commit    │
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│ 3. 执行发版     │
│   make deploy   │
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│ 4. rsync 同步   │
│   代码 + 配置   │
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│ 5. 服务器构建   │
│   docker build  │
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│ 6. 启动容器     │
│   docker up     │
└────────┬────────┘
         │
         ↓
┌─────────────────┐
│ 7. 验证         │
│   查看日志/状态 │
└─────────────────┘
```

---

## 🎯 快速参考

```bash
# 本地开发
make backend              # 启动后端
make dev                  # 启动前后端

# 发布
make deploy               # 发布前后端
make deploy-backend       # 只发布后端
make deploy-frontend      # 只发布前端

# 监控
make deploy-logs          # 查看日志
make deploy-status        # 查看状态

# 配置
vim backend/.env          # 修改本地配置
make env-info             # 查看配置信息
```

---

**最后更新**: 2024-12-26
**维护者**: OWLGIANT
