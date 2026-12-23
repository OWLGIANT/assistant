# Go Router 路由命名规范

## 适用范围

本规范适用于 Go Gin 框架项目中的路由模块，确保路由组织清晰、命名统一、易于维护。

---

## 规则 1：文件组织结构

### 1.1 一模块一文件原则

每个业务模块对应一个独立的路由文件。

```
internal/router/
├── router.go      # 主路由入口
├── health.go      # 健康检查路由
├── user.go        # 用户相关路由
├── chat.go        # 聊天相关路由
├── knowledge.go   # 知识库相关路由
├── tool.go        # 工具配置路由
└── trace.go       # 轨迹查询路由
```

### 1.2 文件命名规范

- **命名方式**：`{module}.go`
- **全小写**，单词间用下划线分隔
- 文件名与业务领域对应

**示例：**
```
user.go          # ✅ 正确
userManagement.go # ❌ 错误：不要使用驼峰
user_mgmt.go     # ❌ 错误：避免缩写
```

---

## 规则 2：注册函数命名

### 2.1 函数命名格式

```go
func register{Module}Routes(routerGroup, handler)
```

- **前缀**：`register`
- **模块名**：首字母大写的模块名
- **后缀**：`Routes`

### 2.2 参数顺序

```go
func registerUserRoutes(v1 *gin.RouterGroup, h *handlers.UserHandler) {
    // 实现
}
```

**参数顺序：**
1. 路由组（`*gin.RouterGroup`）
2. Handler 实例

### 2.3 完整示例

```go
package router

import (
    "github.com/OWLGIANT/assistant/internal/handlers"
    "github.com/gin-gonic/gin"
)

// registerUserRoutes 注册用户相关路由
func registerUserRoutes(v1 *gin.RouterGroup, h *handlers.UserHandler) {
    v1.POST("/user/register", h.Register)
    v1.POST("/user/login", h.Login)
    v1.GET("/user/:user_id", h.GetUser)
    v1.PATCH("/user/:user_id", h.UpdateUser)
    v1.DELETE("/user/:user_id", h.DeleteUser)
}
```

---

## 规则 3：函数注释规范

### 3.1 注释格式

```go
// registerXxxRoutes 注册xxx相关路由
func registerXxxRoutes(...) {
    // 实现
}
```

### 3.2 注释内容

- 简洁说明路由用途
- 不需要详细列举每个路由
- 使用中文注释

**示例：**

```go
// registerChatRoutes 注册聊天相关路由
// registerKnowledgeRoutes 注册知识库相关路由
// registerToolRoutes 注册工具配置路由
```

---

## 规则 4：路由路径命名

### 4.1 路径格式

```
/{resource}                    # 集合操作
/{resource}/:id                # 单个资源操作
/{resource}/:id/{sub-resource} # 嵌套资源
```

### 4.2 命名约定

- **全小写**
- **使用复数形式**（集合资源）
- **使用短横线分隔**（kebab-case）
- **参数使用下划线命名**

**示例：**

```go
// ✅ 正确
v1.GET("/users", h.ListUsers)
v1.GET("/users/:user_id", h.GetUser)
v1.GET("/knowledge-bases", h.ListBases)
v1.GET("/knowledge-bases/:knowledge_base_id", h.GetBase)

// ❌ 错误
v1.GET("/Users", h.ListUsers)              // 不要大写
v1.GET("/user/:userId", h.GetUser)         // 参数使用下划线
v1.GET("/knowledgeBase", h.ListBases)      // 使用短横线分隔
v1.GET("/knowledge_bases", h.ListBases)    // 路径使用短横线，不要下划线
```

### 4.3 RESTful 风格

| HTTP 方法 | 路径 | 说明 |
|-----------|------|------|
| `GET` | `/resources` | 获取资源列表 |
| `POST` | `/resources` | 创建资源 |
| `GET` | `/resources/:id` | 获取单个资源 |
| `PUT` | `/resources/:id` | 完整更新资源 |
| `PATCH` | `/resources/:id` | 部分更新资源 |
| `DELETE` | `/resources/:id` | 删除资源 |

**示例：**

```go
users := v1.Group("/users")
{
    users.GET("", h.ListUsers)         // GET /api/v1/users
    users.POST("", h.CreateUser)       // POST /api/v1/users
    users.GET("/:user_id", h.GetUser)  // GET /api/v1/users/:user_id
    users.PATCH("/:user_id", h.UpdateUser) // PATCH /api/v1/users/:user_id
    users.DELETE("/:user_id", h.DeleteUser) // DELETE /api/v1/users/:user_id
}
```

---

## 规则 5：路由分组

### 5.1 使用 Group 分组

```go
// ✅ 推荐：使用分组
kb := v1.Group("/knowledge")
{
    kb.GET("/bases", h.ListBases)
    kb.POST("/bases", h.CreateBase)
    kb.GET("/documents", h.ListDocuments)
}

// ❌ 不推荐：重复前缀
v1.GET("/knowledge/bases", h.ListBases)
v1.POST("/knowledge/bases", h.CreateBase)
v1.GET("/knowledge/documents", h.ListDocuments)
```

### 5.2 嵌套分组

```go
knowledge := v1.Group("/knowledge")
{
    // 知识库
    knowledge.GET("/bases", h.ListBases)
    knowledge.POST("/bases", h.CreateBase)
    
    // 文档子分组
    docs := knowledge.Group("/documents")
    {
        docs.GET("", h.ListDocuments)
        docs.POST("/upload", h.UploadDocuments)
        docs.GET("/:document_id", h.GetDocument)
    }
}
```

---

## 规则 6：主路由入口（router.go）

### 6.1 Setup 函数

```go
// Setup 初始化路由并返回 Gin Engine
func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
    router := gin.Default()
    
    // 中间件配置
    router.Use(middleware.RequestIDMiddleware())
    router.Use(middleware.CORSMiddleware(cfg.CORSOrigins))
    
    // 创建 Handler 实例
    healthHandler := handlers.NewHealthHandler(db, cfg)
    userHandler := handlers.NewUserHandler(db)
    chatHandler := handlers.NewChatHandler(db, cfg)
    
    // 注册根路由
    registerHealthRoutes(router, healthHandler)
    
    // 注册 API v1 路由
    v1 := router.Group(cfg.APIV1Prefix)
    {
        registerHealthRoutes(v1, healthHandler)
        registerUserRoutes(v1, userHandler)
        registerChatRoutes(v1, chatHandler)
    }
    
    return router
}
```

### 6.2 职责分离

| 文件 | 职责 |
|------|------|
| `router.go` | 统一入口、中间件配置、路由组装 |
| `{module}.go` | 只负责本模块的路由注册 |

---

## 规则 7：中间件

### 7.1 全局中间件顺序

```go
router := gin.Default()  // Logger + Recovery

// 按耗时从少到多排序
router.Use(middleware.RequestIDMiddleware())     // 快
router.Use(middleware.CORSMiddleware(origins))   // 中
router.Use(middleware.AuthMiddleware())          // 慢
```

### 7.2 分组中间件

```go
// 需要认证的路由
auth := v1.Group("/")
auth.Use(middleware.AuthRequired())
{
    auth.POST("/chat/run", h.Run)
    auth.GET("/user/:user_id", h.GetUser)
}

// 管理员路由
admin := v1.Group("/admin")
admin.Use(middleware.AdminRequired())
{
    admin.GET("/users", h.ListAllUsers)
    admin.DELETE("/users/:user_id", h.DeleteUser)
}
```

---

## 规则 8：添加新路由模块

### 8.1 步骤

1. **创建路由文件**（`internal/router/{module}.go`）

```go
package router

import (
    "github.com/OWLGIANT/assistant/internal/handlers"
    "github.com/gin-gonic/gin"
)

// registerAdminRoutes 注册管理员相关路由
func registerAdminRoutes(v1 *gin.RouterGroup, h *handlers.AdminHandler) {
    admin := v1.Group("/admin")
    {
        admin.GET("/users", h.ListUsers)
        admin.DELETE("/users/:user_id", h.DeleteUser)
    }
}
```

2. **在 router.go 中注册**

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

3. **更新文档**
   - 更新 `router/README.md` 的路由清单
   - 如需要，更新 Swagger 注解

---

## 规则 9：路由参数命名

### 9.1 路径参数

使用下划线命名（snake_case）：

```go
// ✅ 正确
v1.GET("/users/:user_id", h.GetUser)
v1.GET("/documents/:document_id", h.GetDocument)
v1.GET("/knowledge-bases/:knowledge_base_id", h.GetBase)

// ❌ 错误
v1.GET("/users/:userId", h.GetUser)        // 不要驼峰
v1.GET("/users/:UserID", h.GetUser)        // 不要大写
v1.GET("/users/:id", h.GetUser)            // 避免泛化命名
```

### 9.2 查询参数

在 Handler 中获取时使用下划线命名：

```go
func (h *Handler) ListUsers(c *gin.Context) {
    page := c.Query("page")
    pageSize := c.Query("page_size")        // ✅ 使用下划线
    userID := c.Query("user_id")            // ✅ 使用下划线
    
    // ❌ 避免
    pageSize := c.Query("pageSize")         // 不要驼峰
}
```

---

## 规则 10：API 版本管理

### 10.1 版本前缀

```go
v1 := router.Group("/api/v1")
v2 := router.Group("/api/v2")
```

### 10.2 配置化

```go
// config/settings.go
type Settings struct {
    APIV1Prefix string `env:"API_V1_PREFIX" envDefault:"/api/v1"`
    APIV2Prefix string `env:"API_V2_PREFIX" envDefault:"/api/v2"`
}

// router.go
v1 := router.Group(cfg.APIV1Prefix)
```

---

## 完整示例

### 文件：internal/router/order.go

```go
package router

import (
    "github.com/OWLGIANT/assistant/internal/handlers"
    "github.com/gin-gonic/gin"
)

// registerOrderRoutes 注册订单相关路由
func registerOrderRoutes(v1 *gin.RouterGroup, h *handlers.OrderHandler) {
    orders := v1.Group("/orders")
    {
        // 订单列表和创建
        orders.GET("", h.ListOrders)
        orders.POST("", h.CreateOrder)
        
        // 单个订单操作
        orders.GET("/:order_id", h.GetOrder)
        orders.PATCH("/:order_id", h.UpdateOrder)
        orders.DELETE("/:order_id", h.CancelOrder)
        
        // 订单子资源
        orders.GET("/:order_id/items", h.GetOrderItems)
        orders.POST("/:order_id/pay", h.PayOrder)
    }
}
```

### 文件：internal/router/router.go

```go
package router

import (
    "github.com/OWLGIANT/assistant/internal/config"
    "github.com/OWLGIANT/assistant/internal/handlers"
    "github.com/OWLGIANT/assistant/internal/middleware"
    "github.com/OWLGIANT/assistant/internal/store"
    "github.com/gin-gonic/gin"
)

// Setup 初始化路由并返回 Gin Engine
func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
    router := gin.Default()
    
    // 全局中间件
    router.Use(middleware.RequestIDMiddleware())
    router.Use(middleware.CORSMiddleware(cfg.CORSOrigins))
    
    // 创建 Handler
    healthHandler := handlers.NewHealthHandler(db, cfg)
    userHandler := handlers.NewUserHandler(db)
    orderHandler := handlers.NewOrderHandler(db)
    
    // 根路由
    registerHealthRoutes(router, healthHandler)
    
    // API v1 路由组
    v1 := router.Group(cfg.APIV1Prefix)
    {
        registerHealthRoutes(v1, healthHandler)
        registerUserRoutes(v1, userHandler)
        registerOrderRoutes(v1, orderHandler)
    }
    
    return router
}
```

---

## 自检清单

新增或修改路由时，请确认：

- [ ] 路由文件命名使用小写和下划线
- [ ] 注册函数命名为 `register{Module}Routes`
- [ ] 函数有中文注释说明
- [ ] 路径使用小写和短横线
- [ ] 路径参数使用下划线命名
- [ ] 使用 `Group()` 组织相关路由
- [ ] 遵循 RESTful 风格
- [ ] 在 `router.go` 中正确注册
- [ ] 更新了路由文档
- [ ] 添加了 Swagger 注解

---

## 常见错误

### ❌ 错误示例

```go
// 1. 文件名使用驼峰
// userManagement.go

// 2. 函数命名不规范
func UserRoutes(v1 *gin.RouterGroup, h *handlers.UserHandler) {}
func RegisterUser(v1 *gin.RouterGroup, h *handlers.UserHandler) {}

// 3. 路径命名混乱
v1.GET("/Users", h.ListUsers)
v1.GET("/user/:userId", h.GetUser)
v1.GET("/knowledge_bases", h.ListBases)

// 4. 重复前缀，不使用分组
v1.GET("/knowledge/bases", h.ListBases)
v1.GET("/knowledge/documents", h.ListDocuments)
v1.GET("/knowledge/settings", h.GetSettings)
```

### ✅ 正确示例

```go
// 1. 文件名小写下划线
// user.go

// 2. 函数命名规范
func registerUserRoutes(v1 *gin.RouterGroup, h *handlers.UserHandler) {}

// 3. 路径命名清晰
v1.GET("/users", h.ListUsers)
v1.GET("/users/:user_id", h.GetUser)
v1.GET("/knowledge-bases", h.ListBases)

// 4. 使用分组
knowledge := v1.Group("/knowledge")
{
    knowledge.GET("/bases", h.ListBases)
    knowledge.GET("/documents", h.ListDocuments)
    knowledge.GET("/settings", h.GetSettings)
}
```

---

## 参考资源

- [Gin 官方文档](https://gin-gonic.com/docs/)
- [RESTful API 设计指南](https://restfulapi.net/)
- [项目 Store 层规范](./store.md)
- [项目 Swagger 规范](./go-swagger.md)

---

**维护者：** Backend Team  
**最后更新：** 2024-12
