# Router 路由模块

## 目录结构

```
internal/router/
├── router.go      # 主路由入口，初始化 Gin Engine 和中间件
├── health.go      # 健康检查路由
├── user.go        # 用户相关路由
├── chat.go        # 聊天相关路由
├── knowledge.go   # 知识库相关路由
├── tool.go        # 工具配置路由
└── trace.go       # 轨迹查询路由
```

## 设计原则

### 1. 一表一文件原则
- 每个业务模块对应一个独立的路由文件
- 文件名与业务领域对应（如 `user.go` → 用户业务）

### 2. 职责分离
- **router.go**：统一入口，负责中间件配置和路由组装
- **模块文件**：只负责本模块的路由注册，不包含业务逻辑

### 3. 命名约定
- 注册函数命名：`register{Module}Routes`
- 参数顺序：`(routerGroup, handler)`
- 函数注释：说明路由用途

## 使用方式

### 在 main.go 中使用

```go
import (
    "github.com/OWLGIANT/assistant/internal/config"
    "github.com/OWLGIANT/assistant/internal/router"
    "github.com/OWLGIANT/assistant/internal/store"
)

func main() {
    cfg := config.LoadSettings()
    db, _ := store.NewStore(cfg)
    
    // 一行代码初始化所有路由
    r := router.Setup(cfg, db)
    
    r.Run(":8080")
}
```

### 添加新的路由模块

1. **创建新的路由文件**（如 `internal/router/admin.go`）：

```go
package router

import (
    "github.com/OWLGIANT/assistant/internal/handlers"
    "github.com/gin-gonic/gin"
)

// registerAdminRoutes 注册管理员相关路由。
func registerAdminRoutes(v1 *gin.RouterGroup, h *handlers.AdminHandler) {
    admin := v1.Group("/admin")
    {
        admin.GET("/users", h.ListUsers)
        admin.DELETE("/users/:user_id", h.DeleteUser)
    }
}
```

2. **在 router.go 中注册**：

```go
func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
    // ... 现有代码 ...
    
    adminHandler := handlers.NewAdminHandler(db)
    
    v1 := router.Group(cfg.APIV1Prefix)
    {
        // ... 现有路由 ...
        registerAdminRoutes(v1, adminHandler)  // ← 添加这一行
    }
    
    return router
}
```

## 路由清单

### 根路由（无前缀）
```
GET  /                      # 根路径
GET  /health                # 健康检查
GET  /api/status            # 状态检查
HEAD /api/status            # 状态检查（HEAD）
```

### API v1 路由（前缀：`/api/v1`）

#### 健康检查
```
GET  /api/v1/ping           # Ping 检查
GET  /api/v1/version        # 版本信息
```

#### 用户管理
```
POST   /api/v1/user/register                # 用户注册
POST   /api/v1/user/login                   # 用户登录
GET    /api/v1/user/:user_id                # 获取用户信息
PATCH  /api/v1/user/:user_id                # 更新用户信息
DELETE /api/v1/user/:user_id                # 删除用户
```

#### 聊天会话
```
POST /api/v1/chat/run                                        # 运行聊天（支持 SSE 流式）
GET  /api/v1/chat/sessions                                   # 获取会话列表
GET  /api/v1/chat/sessions/:session_id/messages              # 获取会话消息
POST /api/v1/chat/questions/:question_id/answer              # 回答问题并续跑
```

#### 知识库管理
```
# 知识库 CRUD
GET    /api/v1/knowledge/bases                               # 列出知识库
POST   /api/v1/knowledge/bases                               # 创建知识库
PATCH  /api/v1/knowledge/bases/:knowledge_base_id            # 更新知识库
DELETE /api/v1/knowledge/bases/:knowledge_base_id            # 删除知识库

# 知识库绑定
PUT /api/v1/knowledge/sessions/:session_id/knowledge-bases   # 绑定会话知识库
GET /api/v1/knowledge/sessions/:session_id/knowledge-bases   # 获取会话知识库
GET /api/v1/knowledge/agents/:agent_id/knowledge-bases       # 获取 Agent 知识库
PUT /api/v1/knowledge/agents/:agent_id/knowledge-bases       # 绑定 Agent 知识库

# 配置管理
GET /api/v1/knowledge/ingest-defaults                        # 获取摄入默认值
PUT /api/v1/knowledge/ingest-defaults                        # 保存摄入默认值
GET /api/v1/knowledge/rag-settings                           # 获取 RAG 设置
PUT /api/v1/knowledge/rag-settings                           # 保存 RAG 设置
GET /api/v1/knowledge/runtime-info                           # 获取运行时信息

# 文档管理
GET    /api/v1/knowledge/documents                           # 列出文档
POST   /api/v1/knowledge/documents/upload                    # 上传文档
GET    /api/v1/knowledge/documents/:document_id              # 获取文档
PUT    /api/v1/knowledge/documents/:document_id              # 更新文档
PATCH  /api/v1/knowledge/documents/:document_id/metadata     # 更新文档元数据
POST   /api/v1/knowledge/documents/:document_id/retry        # 重试文档处理
DELETE /api/v1/knowledge/documents/:document_id              # 删除文档
POST   /api/v1/knowledge/documents/:document_id/reload-source # 重新加载文档源

# 功能性接口
POST /api/v1/knowledge/ingest-preview                        # 预览摄入
POST /api/v1/knowledge/retrieve-test                         # 测试检索
GET  /api/v1/knowledge/audit-logs                            # 审计日志
```

#### 工具配置
```
GET    /api/v1/tools                 # 获取工具配置
PATCH  /api/v1/tools/config          # 更新工具配置
DELETE /api/v1/tools/config          # 重置工具配置
```

#### 轨迹查询
```
GET /api/v1/traces                   # 列出轨迹
GET /api/v1/traces/:run_id           # 获取指定轨迹
```

## 中间件

### 全局中间件（按顺序）
1. **Gin 默认中间件**
   - Logger：请求日志
   - Recovery：panic 恢复

2. **RequestID 中间件**
   - 生成唯一请求 ID
   - 通过 `X-Request-ID` header 传递

3. **CORS 中间件**
   - 跨域资源共享配置
   - 允许的来源：通过 `cfg.CORSOrigins` 配置

### 添加自定义中间件

在 `router.go` 的 `Setup` 函数中添加：

```go
func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
    router := gin.Default()
    
    // 添加自定义中间件
    router.Use(middleware.RequestIDMiddleware())
    router.Use(middleware.AuthMiddleware())       // ← 新增
    router.Use(middleware.RateLimitMiddleware())  // ← 新增
    
    // ... 其他代码 ...
}
```

## 路由分组策略

### 按功能分组
```go
// 知识库路由使用子分组
kb := v1.Group("/knowledge")
{
    kb.GET("/bases", ...)
    kb.POST("/bases", ...)
}
```

### 按权限分组（示例）
```go
// 公开路由
public := v1.Group("/public")
{
    public.GET("/articles", ...)
}

// 需要认证的路由
auth := v1.Group("/")
auth.Use(middleware.AuthRequired())
{
    auth.POST("/chat/run", ...)
    auth.GET("/user/:user_id", ...)
}
```

## 测试

### 测试所有路由是否注册

```go
package router_test

import (
    "testing"
    "github.com/stretchr/testify/assert"
)

func TestRouterSetup(t *testing.T) {
    cfg := config.LoadSettings()
    db, _ := store.NewStore(cfg)
    
    r := router.Setup(cfg, db)
    
    routes := r.Routes()
    assert.Greater(t, len(routes), 0, "应该注册了路由")
    
    // 检查特定路由是否存在
    hasHealthRoute := false
    for _, route := range routes {
        if route.Path == "/health" && route.Method == "GET" {
            hasHealthRoute = true
            break
        }
    }
    assert.True(t, hasHealthRoute, "应该有健康检查路由")
}
```

### 测试路由响应

```bash
# 测试健康检查
curl http://localhost:8080/health

# 测试 API v1
curl http://localhost:8080/api/v1/ping

# 测试用户注册
curl -X POST http://localhost:8080/api/v1/user/register \
  -H "Content-Type: application/json" \
  -d '{"username":"test","password":"123456"}'
```

## 性能优化建议

### 1. 路由缓存
Gin 会自动缓存路由匹配结果，无需额外配置。

### 2. 中间件顺序
将耗时少的中间件放在前面（如 RequestID），耗时多的放后面（如认证）。

### 3. 分组使用
合理使用 `Group()` 可以减少路由匹配时间：

```go
// ✅ 推荐：使用分组
api := router.Group("/api/v1")
api.GET("/users", ...)
api.GET("/posts", ...)

// ❌ 不推荐：重复前缀
router.GET("/api/v1/users", ...)
router.GET("/api/v1/posts", ...)
```

## 维护指南

### 添加新路由
1. 在对应的模块文件中添加路由
2. 如果是新模块，创建新文件并在 `router.go` 中注册
3. 更新本 README 的路由清单

### 修改现有路由
1. 在对应的模块文件中修改
2. 确保不破坏现有 API 契约
3. 更新 API 文档

### 删除废弃路由
1. 先标记为 `Deprecated`
2. 通知客户端迁移
3. 经过一个版本周期后再删除

## 对比 Python 版本

本 Go 路由结构对齐 Python FastAPI 的路由组织方式：

| Python | Go | 说明 |
|--------|----|----|
| `app/api/router.py` | `internal/router/router.go` | 主路由入口 |
| `app/api/routes/chat.py` | `internal/router/chat.go` | 聊天路由 |
| `app/api/routes/knowledge.py` | `internal/router/knowledge.go` | 知识库路由 |
| `APIRouter.include_router()` | `v1.Group()` | 路由分组 |

---

**维护者：** Backend Team  
**最后更新：** 2024-12
