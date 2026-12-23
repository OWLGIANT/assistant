# Assistant API - Go + Gin 重写版本

这是 Python FastAPI 后端的 Go + Gin 完整重写版本。

## 项目结构

```
backend-go/
├── cmd/
│   └── server/          # 主程序入口
│       └── main.go
├── internal/
│   ├── config/          # 配置管理
│   │   └── config.go
│   ├── handlers/        # HTTP 处理器（对应 Python 的 routes）
│   │   ├── chat.go
│   │   ├── health.go
│   │   ├── knowledge.go
│   │   ├── tool.go
│   │   ├── trace.go
│   │   └── user.go
│   ├── middleware/      # 中间件
│   │   └── request_id.go
│   ├── models/          # 数据模型（对应 Python 的 models）
│   │   └── models.go
│   └── store/           # 数据库操作层（对应 Python 的 store）
│       ├── store.go
│       ├── user.go
│       ├── session.go
│       ├── conversation.go
│       └── other.go
├── .env.example         # 环境变量示例
├── .gitignore
├── go.mod
├── go.sum
├── Dockerfile
├── Makefile
└── README.md
```

## 技术栈

- **Web 框架**: Gin
- **ORM**: GORM (支持 SQLite 和 PostgreSQL)
- **数据库**: SQLite (开发) / PostgreSQL (生产)
- **密码加密**: bcrypt
- **配置管理**: godotenv
- **向量支持**: pgvector (PostgreSQL)

## 快速开始

### 1. 初始化项目

```bash
make init
```

### 2. 配置环境变量

编辑 `.env` 文件，配置数据库、LLM API 等参数。

### 3. 运行服务

```bash
# 开发模式
make run

# 或使用热重载（需要安装 air）
make dev
```

### 4. 访问 API

服务默认运行在 `http://localhost:8000`

- 健康检查: `GET /health`
- API 文档: `GET /` (返回基本信息)
- API 前缀: `/api/v1`

## API 端点

### 健康检查
- `GET /health` - 健康检查（包含数据库状态）
- `GET /api/v1/ping` - 简单 ping

### 用户管理
- `POST /api/v1/user/register` - 用户注册
- `POST /api/v1/user/login` - 用户登录
- `GET /api/v1/user/profile` - 获取用户信息
- `PUT /api/v1/user/profile` - 更新用户信息

### 聊天会话
- `POST /api/v1/chat/sessions` - 创建会话
- `GET /api/v1/chat/sessions` - 获取会话列表
- `GET /api/v1/chat/sessions/:id/history` - 获取会话历史
- `POST /api/v1/chat/message` - 发送消息
- `DELETE /api/v1/chat/sessions/:id` - 删除会话
- `PUT /api/v1/chat/sessions/:id/title` - 更新会话标题

### 工具配置
- `GET /api/v1/tools` - 列出可用工具
- `GET /api/v1/tools/:name` - 获取工具配置
- `PUT /api/v1/tools/:name` - 更新工具配置

### 知识库（占位）
- `GET /api/v1/knowledge/bases` - 列出知识库
- `POST /api/v1/knowledge/upload` - 上传文档
- `GET /api/v1/knowledge/search` - 搜索知识库

### 链路追踪
- `GET /api/v1/traces` - 获取链路追踪记录

## 开发命令

```bash
make help          # 显示所有可用命令
make build         # 编译项目
make run           # 运行项目
make dev           # 开发模式（热重载）
make test          # 运行测试
make test-coverage # 测试覆盖率
make clean         # 清理编译产物
make fmt           # 格式化代码
make lint          # 代码检查
```

## Docker 部署

```bash
# 构建镜像
make docker-build

# 运行容器
make docker-run
```

## 数据库迁移

项目使用 GORM 的 AutoMigrate 功能，启动时自动创建/更新表结构。

支持的数据库：
- SQLite: `sqlite://./assistant.db`
- PostgreSQL: `postgres://user:pass@localhost:5432/dbname?sslmode=disable`

## 与 Python 版本的对应关系

| Python 模块 | Go 模块 | 说明 |
|------------|---------|------|
| `app/main.py` | `cmd/server/main.go` | 主程序入口 |
| `app/core/config.py` | `internal/config/config.go` | 配置管理 |
| `app/core/middleware.py` | `internal/middleware/` | 中间件 |
| `app/store/` | `internal/store/` | 数据库操作层 |
| `app/api/routes/` | `internal/handlers/` | API 处理器 |
| `app/schemas/` | `internal/handlers/` (请求/响应结构) | 数据模型 |
| `app/models/` | `internal/models/` | ORM 模型 |

## Store 层规则

遵循项目的 store 层约定：

1. **一表一文件**: 每个表的模型定义与 SQL 操作在同一文件
2. **门面模式**: `store.go` 组装所有子 Store，对外提供统一接口
3. **操作约定**:
   - 只做数据库读写，不做业务判断
   - 局部更新只更新传入的字段
   - 删除/更新返回 `bool`，查询返回对象或 `nil`
   - 每次操作使用短会话，自动提交/回滚

## 注意事项

1. **认证**: 当前使用简化的认证方案（user_id 作为 token），生产环境应使用 JWT
2. **LLM 集成**: 聊天功能返回占位回复，需要集成实际的 LLM API
3. **知识库 RAG**: 知识库功能为占位实现，需要完成向量检索、Embedding 等功能
4. **错误处理**: 建议添加统一的错误处理中间件
5. **日志**: 可以集成 zap 或 logrus 替代标准库 log

## 下一步开发

- [ ] 实现 JWT 认证中间件
- [ ] 集成 LLM API（OpenAI、Anthropic 等）
- [ ] 实现 Embedding 客户端
- [ ] 完成知识库 RAG 功能
- [ ] 实现工具系统（MCP 集成）
- [ ] 添加用户记忆管理
- [ ] 实现流式响应
- [ ] 添加 API 文档（Swagger）
- [ ] 完善测试覆盖率
- [ ] 性能优化和监控

## License

MIT
