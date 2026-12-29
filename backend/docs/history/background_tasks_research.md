# Agent 后台任务处理方案调研

## 🎯 需求场景

- **离线任务**：沙箱代码执行、量化策略回测
- **长时间运行**：任务执行时间可能很长，不能阻塞对话
- **状态追踪**：用户需要查看任务进度和结果

---

## 📊 GitHub 主流方案总结

### 1. **Celery + Redis/RabbitMQ**（最成熟）

#### 代表项目：
- **pulse-agentic-lakehouse** - Celery + Redis
- **fastapi-queues** - FastAPI + Celery + Redis
- **celery-task-pipeline** - 生产级任务管道

#### 架构：
```
FastAPI/Gin HTTP API (Producer)
    ↓ 提交任务
Redis/RabbitMQ (Message Broker)
    ↓ 分发任务
Celery Workers (Consumer)
    ↓ 执行任务
PostgreSQL/Redis (Result Backend)
    ↓ 存储结果
用户轮询/WebSocket 获取状态
```

#### 优点：
- ✅ 生产级稳定性
- ✅ 支持分布式多 Worker
- ✅ 自带重试、调度、监控（Flower）
- ✅ 生态成熟，文档丰富

#### 缺点：
- ❌ Python 专属（你的后端是 Go）
- ❌ 依赖较重（需要 Redis/RabbitMQ + Celery）

---

### 2. **PostgreSQL 任务队列**（适合 Go）

#### 代表项目：
- **eumemic/aios** - Postgres-backed job queue
- **vbgate/opencode-supertask** - SQLite 任务队列

#### 架构：
```
Go HTTP API
    ↓ INSERT INTO tasks (status='pending')
PostgreSQL tasks 表
    ↓ 后台 Worker 轮询
Go Worker Pool
    ↓ 执行任务，UPDATE status
用户查询任务状态
```

#### 实现方式：
```sql
CREATE TABLE tasks (
    id UUID PRIMARY KEY,
    type VARCHAR(50),          -- 'sandbox_run', 'backtest'
    status VARCHAR(20),         -- 'pending', 'running', 'completed', 'failed'
    input JSONB,               -- 任务输入参数
    output JSONB,              -- 任务结果
    progress INT DEFAULT 0,     -- 进度 0-100
    error TEXT,
    created_at TIMESTAMP,
    started_at TIMESTAMP,
    completed_at TIMESTAMP
);

CREATE INDEX idx_tasks_status ON tasks(status, created_at);
```

#### Go Worker 实现：
```go
// 轮询模式
func (w *Worker) Start(ctx context.Context) {
    ticker := time.NewTicker(5 * time.Second)
    for {
        select {
        case <-ticker.C:
            w.processPendingTasks()
        case <-ctx.Done():
            return
        }
    }
}

// 或者用 LISTEN/NOTIFY（PostgreSQL 专属）
func (w *Worker) ListenForTasks(ctx context.Context) {
    conn.Exec("LISTEN new_task")
    for {
        notification := <-listener.Notify
        w.processTask(notification.Extra)
    }
}
```

#### 优点：
- ✅ 无额外依赖（复用现有 PostgreSQL）
- ✅ Go 原生支持
- ✅ 简单直接
- ✅ 任务状态持久化

#### 缺点：
- ❌ 轮询有延迟（可用 LISTEN/NOTIFY 优化）
- ❌ 扩展性不如专业消息队列

---

### 3. **SQS + Lambda**（云原生）

#### 代表项目：
- **ojackson08/ai-agent-orchestration-gateway** - SQS + Lambda

#### 架构：
```
API Gateway 接收请求
    ↓
Lambda 规范化任务
    ↓
SQS 队列缓冲
    ↓
Agent 拉取任务执行
```

#### 优点：
- ✅ 完全托管，无需维护
- ✅ 自动扩展
- ✅ 零任务丢失

#### 缺点：
- ❌ 云厂商锁定
- ❌ 成本较高
- ❌ 本地开发不便

---

### 4. **Redis Stream + Go Worker**（轻量推荐）

#### 代表项目：
- **block/agent-task-queue** - 本地任务队列
- **Agent-CI/agentexec** - Redis-backed task queues

#### 架构：
```
Go API
    ↓ XADD stream
Redis Streams
    ↓ XREADGROUP
Go Worker Pool
    ↓ 执行任务
PostgreSQL 存储结果
```

#### Go 实现示例：
```go
// 提交任务
func (s *Service) SubmitTask(task *Task) (string, error) {
    taskID := uuid.New().String()
    taskJSON, _ := json.Marshal(task)
    
    // 写入 Redis Stream
    s.redis.XAdd(ctx, &redis.XAddArgs{
        Stream: "tasks",
        Values: map[string]interface{}{
            "id": taskID,
            "data": taskJSON,
        },
    })
    
    // 保存到数据库
    s.db.CreateTask(taskID, task)
    return taskID, nil
}

// Worker 消费
func (w *Worker) Start() {
    for {
        streams := w.redis.XReadGroup(ctx, &redis.XReadGroupArgs{
            Group:    "workers",
            Consumer: w.id,
            Streams:  []string{"tasks", ">"},
            Count:    1,
            Block:    0,
        })
        
        for _, msg := range streams[0].Messages {
            w.processTask(msg)
            w.redis.XAck(ctx, "tasks", "workers", msg.ID)
        }
    }
}
```

#### 优点：
- ✅ 轻量级，易集成
- ✅ 支持消费者组（多 Worker）
- ✅ 自动重试（XPENDING）
- ✅ Go 生态友好

#### 缺点：
- ❌ 功能不如 Celery 丰富
- ❌ 需要自己实现监控

---

### 5. **文件系统队列**（极简方案）

#### 代表项目：
- **Atman36/multi-agent-cli-orchestrator** - 文件队列
- **dhzyw/long-task-runner** - 本地队列

#### 架构：
```
创建任务文件：tasks/pending/{taskID}.json
    ↓
Worker 扫描目录
    ↓
移动到 tasks/running/{taskID}.json
    ↓
执行完成后移动到 tasks/completed/{taskID}.json
```

#### 优点：
- ✅ 零依赖
- ✅ 适合单机小规模
- ✅ 易于调试

#### 缺点：
- ❌ 性能差
- ❌ 不支持分布式
- ❌ 文件锁问题

---

## 🎯 推荐方案对比

| 方案 | 复杂度 | 性能 | 扩展性 | Go 友好度 | 适用场景 |
|------|--------|------|--------|-----------|----------|
| **PostgreSQL 队列** | ⭐⭐ | ⭐⭐⭐ | ⭐⭐⭐ | ⭐⭐⭐⭐⭐ | 中小规模、单机/小集群 |
| **Redis Stream** | ⭐⭐⭐ | ⭐⭐⭐⭐⭐ | ⭐⭐⭐⭐ | ⭐⭐⭐⭐⭐ | 高性能、需要实时性 |
| **Celery** | ⭐⭐⭐⭐ | ⭐⭐⭐⭐ | ⭐⭐⭐⭐⭐ | ⭐ | Python 项目、企业级 |
| **文件队列** | ⭐ | ⭐ | ⭐ | ⭐⭐⭐⭐⭐ | 原型验证、单机 |

---

## 💡 针对你的项目的建议

### 方案 A：PostgreSQL 任务队列（推荐）

**理由**：
- 你已经有 PostgreSQL
- 无需新增依赖
- Go 实现简单
- 适合中小规模

**数据库设计**：
```sql
CREATE TABLE background_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id),
    type VARCHAR(50) NOT NULL,  -- 'sandbox_run', 'backtest', 'data_analysis'
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    input JSONB NOT NULL,
    output JSONB,
    progress INT DEFAULT 0,
    logs TEXT,
    error TEXT,
    created_at TIMESTAMP DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    expires_at TIMESTAMP
);

CREATE INDEX idx_tasks_user_status ON background_tasks(user_id, status);
CREATE INDEX idx_tasks_pending ON background_tasks(status, created_at) WHERE status = 'pending';
```

**Go Worker 实现**：
```go
// pkg/worker/worker.go
type Worker struct {
    store *store.Store
    cfg   *config.Settings
}

func (w *Worker) Start(ctx context.Context) {
    ticker := time.NewTicker(5 * time.Second)
    defer ticker.Stop()
    
    for {
        select {
        case <-ticker.C:
            w.processPendingTasks(ctx)
        case <-ctx.Done():
            return
        }
    }
}

func (w *Worker) processPendingTasks(ctx context.Context) {
    tasks, err := w.store.FetchPendingTasks(10)
    if err != nil {
        log.Error("fetch tasks failed", err)
        return
    }
    
    for _, task := range tasks {
        go w.executeTask(ctx, task)
    }
}

func (w *Worker) executeTask(ctx context.Context, task *Task) {
    // 更新状态为 running
    w.store.UpdateTaskStatus(task.ID, "running")
    
    // 执行任务
    result, err := w.runTask(ctx, task)
    
    // 更新结果
    if err != nil {
        w.store.CompleteTask(task.ID, nil, err.Error())
    } else {
        w.store.CompleteTask(task.ID, result, "")
    }
}
```

**API 接口**：
```go
// POST /api/v1/tasks - 提交任务
// GET  /api/v1/tasks/:id - 查询任务状态
// GET  /api/v1/tasks - 列出我的任务
// DELETE /api/v1/tasks/:id - 取消任务
```

**前端展示**：
- 在左侧边栏添加「任务」入口
- 展示任务列表（进行中、已完成）
- 点击任务查看详情和日志
- 长轮询或 WebSocket 实时更新进度

---

### 方案 B：Redis Stream（高性能需求）

如果未来需要：
- 高并发任务提交
- 实时性要求高
- 多 Worker 负载均衡

可以考虑 Redis Stream + PostgreSQL 混合：
- Redis Stream 做任务队列（快速分发）
- PostgreSQL 存储任务历史和结果（持久化）

---

## 📚 参考项目代码

### 1. PostgreSQL 队列实现
- **eumemic/aios**
  - `pkg/queue/postgres.go` - PostgreSQL 任务队列
  - `pkg/worker/runner.go` - Worker 实现

### 2. Redis Stream 实现
- **Agent-CI/agentexec**
  - `internal/queue/redis.go` - Redis Stream 封装
  - `cmd/worker/main.go` - Worker 启动

### 3. 任务状态管理
- **vbgate/opencode-supertask**
  - `internal/task/state.go` - 状态机
  - `internal/task/progress.go` - 进度追踪

---

## 🛠️ 实现步骤（PostgreSQL 方案）

### 阶段 1：基础架构
1. 创建 `background_tasks` 表
2. 实现 `pkg/worker/worker.go` - Worker 框架
3. 实现 `internal/store/task.go` - 任务 CRUD

### 阶段 2：任务执行器
1. 实现 `pkg/worker/executor.go` - 任务执行器接口
2. 实现 `pkg/worker/sandbox.go` - 沙箱执行器
3. 实现 `pkg/worker/backtest.go` - 回测执行器

### 阶段 3：API 和前端
1. 添加任务 API 路由
2. 前端添加「任务」页面
3. 实现进度轮询/WebSocket

---

## 🎓 总结

**最适合你的方案**：**PostgreSQL 任务队列**

**原因**：
1. 你的技术栈是 Go + PostgreSQL
2. 中小规模应用，不需要过度设计
3. 实现简单，易于调试
4. 可扩展性足够（单机支持几千 TPS）
5. 未来需要扩展时可以迁移到 Redis Stream

**下一步**：
1. 我可以帮你设计完整的数据库 Schema
2. 实现 Worker 框架
3. 添加示例任务类型（沙箱、回测）
4. 前端添加任务管理页面

需要我开始实现吗？
