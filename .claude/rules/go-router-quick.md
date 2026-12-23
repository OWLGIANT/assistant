# Go Router 快速参考

## 🎯 核心要点

### 1. 文件组织
```
internal/router/
├── router.go      # 主入口
└── {module}.go    # 模块路由
```

### 2. 注册函数格式
```go
// register{Module}Routes 注册xxx相关路由
func register{Module}Routes(v1 *gin.RouterGroup, h *handlers.Handler) {
    // 实现
}
```

### 3. 路径命名规则
```go
// ✅ 正确
GET  /users                    // 小写复数
GET  /users/:user_id           // 参数用下划线
GET  /knowledge-bases          // 多词用短横线

// ❌ 错误
GET  /Users                    // 不要大写
GET  /users/:userId            // 参数不用驼峰
GET  /knowledge_bases          // 路径不用下划线
```

### 4. RESTful 映射
| 方法 | 路径 | 说明 |
|------|------|------|
| `GET` | `/resources` | 列表 |
| `POST` | `/resources` | 创建 |
| `GET` | `/resources/:id` | 详情 |
| `PATCH` | `/resources/:id` | 更新 |
| `DELETE` | `/resources/:id` | 删除 |

### 5. 使用分组
```go
// ✅ 推荐
users := v1.Group("/users")
{
    users.GET("", h.List)
    users.POST("", h.Create)
    users.GET("/:user_id", h.Get)
}

// ❌ 不推荐
v1.GET("/users", h.List)
v1.POST("/users", h.Create)
v1.GET("/users/:user_id", h.Get)
```

## 📋 新增模块模板

### 1. 创建路由文件（`internal/router/order.go`）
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
        orders.GET("", h.ListOrders)
        orders.POST("", h.CreateOrder)
        orders.GET("/:order_id", h.GetOrder)
        orders.PATCH("/:order_id", h.UpdateOrder)
        orders.DELETE("/:order_id", h.DeleteOrder)
    }
}
```

### 2. 在 router.go 中注册
```go
func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
    // ...
    orderHandler := handlers.NewOrderHandler(db)
    
    v1 := router.Group(cfg.APIV1Prefix)
    {
        // ... 其他路由
        registerOrderRoutes(v1, orderHandler)  // ← 添加
    }
    return router
}
```

## ✅ 自检清单
- [ ] 文件名：小写 + 下划线（`user.go`）
- [ ] 函数名：`register{Module}Routes`
- [ ] 有中文注释
- [ ] 路径：小写 + 短横线
- [ ] 参数：下划线（`:user_id`）
- [ ] 使用 `Group()` 分组
- [ ] 遵循 RESTful
- [ ] 在 `router.go` 注册
- [ ] 更新文档

## 🚫 常见错误
```go
// ❌ 错误
userManagement.go              // 文件名不要驼峰
func UserRoutes(...)          // 函数名不规范
GET /Users                    // 路径不要大写
GET /user/:userId             // 参数不要驼峰
GET /knowledge_bases          // 路径不要下划线
v1.GET("/api/users", ...)     // Group 内不要重复前缀
```

## 🎓 相关文档
- 完整规范：`.claude/rules/go-router.md`
- Swagger 规范：`.claude/rules/go-swagger.md`
- Store 规范：`.claude/rules/store.md`
