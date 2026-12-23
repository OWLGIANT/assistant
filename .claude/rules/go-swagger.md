# Go Gin Swagger 规范

## 适用范围

本规范适用于 Go Gin 框架项目中的 Handler 和 DTO 代码，确保代码规范统一并能正确生成 Swagger API 文档。

---

## 规则 1：DTO 结构体注释规范

### 1.1 结构体注释

**每个 struct 必须有中文描述注释**：

```go
// StructName 中文描述
```

### 1.2 字段注释

**每个字段必须有行尾中文注释**：

```go
type ExampleRequest struct {
    ID   uint   `json:"id" binding:"required"`   // 用户ID
    Name string `json:"name" binding:"required"` // 用户名称
}
```

### 1.3 枚举字段注释

**枚举字段必须列出所有可选值**：

```go
type OrderResponse struct {
    Status int8 `json:"status"` // 状态：0=待支付 1=已支付 2=已完成 3=已取消
}
```

### 1.4 金额字段注释

**金额字段必须注明币种**：

```go
type BalanceResponse struct {
    TotalUSD     decimal.Decimal `json:"total_usd"`      // 总余额(USD)
    LockedBTC    decimal.Decimal `json:"locked_btc"`     // 锁定金额(BTC)
    AvailableETH decimal.Decimal `json:"available_eth"`  // 可用金额(ETH)
}
```

### 1.5 完整示例

```go
// CreateOrderRequest 创建订单请求
type CreateOrderRequest struct {
    ProductID uint            `json:"product_id" binding:"required"` // 产品ID
    Quantity  int             `json:"quantity" binding:"required"`   // 数量
    Amount    decimal.Decimal `json:"amount" binding:"required"`     // 金额(USD)
}

// OrderResponse 订单响应
type OrderResponse struct {
    ID         uint            `json:"id"`          // 订单ID
    UserID     uint            `json:"user_id"`     // 用户ID
    ProductID  uint            `json:"product_id"`  // 产品ID
    Quantity   int             `json:"quantity"`    // 数量
    Amount     decimal.Decimal `json:"amount"`      // 金额(USD)
    Status     int8            `json:"status"`      // 状态：0=待支付 1=已支付 2=已发货 3=已完成 4=已取消
    TotalPrice decimal.Decimal `json:"total_price"` // 总价(USD)
    CreatedAt  string          `json:"created_at"`  // 创建时间
}
```

---

## 规则 2：Swagger Tags 规范

### 2.1 用户端接口

**使用中文 Tag**：

```go
// @Tags 认证
// @Tags 用户
// @Tags 订单
// @Tags 产品
```

### 2.2 管理后台接口

**统一使用 `admin-` 前缀**：

```go
// @Tags admin-认证
// @Tags admin-用户
// @Tags admin-订单
// @Tags admin-产品
```

### 2.3 Tag 对照表

| 业务模块 | 用户端 Tag | 管理后台 Tag |
|---------|-----------|-------------|
| 认证     | 认证       | admin-认证    |
| 用户     | 用户       | admin-用户    |
| 订单     | 订单       | admin-订单    |
| 产品     | 产品       | admin-产品    |
| 支付     | 支付       | admin-支付    |
| 文章     | 文章       | admin-文章    |
| 评论     | 评论       | admin-评论    |
| 通知     | 通知       | admin-通知    |
| 知识库   | 知识库     | admin-知识库  |
| 聊天     | 聊天       | admin-聊天    |
| 工具     | 工具       | admin-工具    |

### 2.4 禁止事项

❌ **禁止使用 `管理端-` 前缀**（错误写法）  
❌ **禁止 App 和 Admin 接口共用同一 Tag**

---

## 规则 3：Swagger @Success 响应类型

### 3.1 响应方法与写法对应

根据 Handler 中实际调用的响应方法，选择对应的 `@Success` 写法：

| 响应方法 | @Success 写法 | 场景 |
|---------|--------------|------|
| `response.SuccessWithPage()` | `response.Response{data=response.PageResponse{list=[]dto.XxxResponse}}` | 分页列表 |
| `response.Success()` 返回数组 | `response.Response{data=[]dto.XxxResponse}` | 数组 |
| `response.Success()` 返回对象 | `response.Response{data=dto.XxxResponse}` | 单个对象 |
| `response.Success()` 返回 nil | `response.Response` | 无数据 |

### 3.2 示例

#### 分页响应

```go
// GetOrderList 获取订单列表
// @Success 200 {object} response.Response{data=response.PageResponse{list=[]dto.OrderResponse}}
func (h *OrderHandler) GetOrderList(c *gin.Context) {
    // ... 业务逻辑 ...
    response.SuccessWithPage(c, orders, total, page, pageSize)
}
```

#### 数组响应

```go
// GetCategories 获取所有分类
// @Success 200 {object} response.Response{data=[]dto.CategoryResponse}
func (h *CategoryHandler) GetCategories(c *gin.Context) {
    // ... 业务逻辑 ...
    response.Success(c, categories)
}
```

#### 对象响应

```go
// GetUserInfo 获取用户信息
// @Success 200 {object} response.Response{data=dto.UserInfoResponse}
func (h *UserHandler) GetUserInfo(c *gin.Context) {
    // ... 业务逻辑 ...
    response.Success(c, userInfo)
}
```

#### 无数据响应

```go
// DeleteOrder 删除订单
// @Success 200 {object} response.Response
func (h *OrderHandler) DeleteOrder(c *gin.Context) {
    // ... 业务逻辑 ...
    response.Success(c, nil)
}
```

### 3.3 禁止事项

❌ **禁止：用了 `SuccessWithPage` 却省略 `PageResponse` 嵌套层**

```go
// ❌ 错误
// @Success 200 {object} response.Response{data=[]dto.UserResponse}
func (h *Handler) List(c *gin.Context) {
    response.SuccessWithPage(c, users, total, page, size)
}
```

❌ **禁止：只写 `PageResponse` 不指定 `list` 内的具体 DTO 类型**

```go
// ❌ 错误
// @Success 200 {object} response.Response{data=response.PageResponse}
```

---

## 规则 4：Handler 方法完整 Swagger 注解

### 4.1 注解结构（按顺序）

```go
// MethodName 方法中文描述
// @Summary 一句话摘要
// @Description 详细描述（可选）
// @Tags 模块Tag
// @Accept json          （有请求体时）
// @Produce json
// @Security BearerAuth  （需要认证时）
// @Param name location type required "description"
// @Success 200 {object} response.Response{data=dto.XxxResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response （需要认证时）
// @Failure 500 {object} response.Response
// @Router /api/v1/xxx [method]
```

### 4.2 完整示例

#### 示例 1：用户端 - GET 请求（需认证）

```go
// GetMyProfile 获取我的个人资料
// @Summary 获取我的个人资料
// @Description 获取当前登录用户的详细个人资料信息
// @Tags 用户
// @Accept json
// @Produce json
// @Security BearerAuth
// @Success 200 {object} response.Response{data=dto.UserProfileResponse}
// @Failure 401 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/user/profile [get]
func (h *UserHandler) GetMyProfile(c *gin.Context) {
    userID := middleware.GetUserID(c)
    if userID == 0 {
        response.Unauthorized(c)
        return
    }
    // ... 业务逻辑 ...
}
```

#### 示例 2：管理端 - 分页列表（需认证）

```go
// GetOrderList 获取订单列表
// @Summary 获取订单列表（管理端）
// @Description 分页查询订单列表，支持按关键词、订单状态筛选
// @Tags admin-订单
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param page_size query int false "每页数量，默认20，最大100"
// @Param search query string false "关键词（支持订单号、用户ID）"
// @Param status query int false "订单状态（0=待支付,1=已支付,2=已发货,3=已完成）"
// @Success 200 {object} response.Response{data=response.PageResponse{list=[]dto.OrderResponse}}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/admin/orders [get]
func (h *AdminHandler) GetOrderList(c *gin.Context) {
    // ... 业务逻辑 ...
}
```

#### 示例 3：管理端 - 路径参数

```go
// GetOrderDetail 获取订单详情
// @Summary 获取订单详情（管理端）
// @Description 根据订单ID查询订单详情，包含用户信息、产品信息、支付信息
// @Tags admin-订单
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "订单ID"
// @Success 200 {object} response.Response{data=dto.OrderDetailResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 404 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/admin/orders/{id} [get]
func (h *AdminHandler) GetOrderDetail(c *gin.Context) {
    id, err := parseUint(c.Param("id"))
    // ... 业务逻辑 ...
}
```

#### 示例 4：管理端 - POST 请求体

```go
// AdminLogin 管理员登录
// @Summary 管理员登录
// @Description 使用管理员用户名和密码登录，返回管理端访问令牌
// @Tags admin-认证
// @Accept json
// @Produce json
// @Param request body dto.AdminLoginRequest true "管理员登录请求"
// @Success 200 {object} response.Response{data=dto.AdminLoginResponse}
// @Failure 400 {object} response.Response "参数错误"
// @Failure 401 {object} response.Response "密码错误"
// @Failure 403 {object} response.Response "账号被禁用"
// @Failure 404 {object} response.Response "账号不存在"
// @Failure 500 {object} response.Response "服务器内部错误"
// @Router /api/v1/admin/login [post]
func (h *AdminHandler) AdminLogin(c *gin.Context) {
    var req dto.AdminLoginRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "Invalid request parameters")
        return
    }
    // ... 业务逻辑 ...
}
```

#### 示例 5：用户端 - POST 无认证

```go
// UserLogin 用户登录
// @Summary 用户登录
// @Description 使用用户名和密码登录系统
// @Tags 认证
// @Accept json
// @Produce json
// @Param request body dto.LoginRequest true "登录请求"
// @Success 200 {object} response.Response{data=dto.LoginResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/auth/login [post]
func (h *AuthHandler) UserLogin(c *gin.Context) {
    // ... 业务逻辑 ...
}
```

### 4.3 @Param 参数说明

| location | 说明 | 示例 |
|----------|------|------|
| `query` | URL 查询参数 | `?page=1&size=20` |
| `path` | URL 路径参数 | `/users/{id}` |
| `body` | 请求体（JSON） | POST/PUT 的 body |
| `header` | HTTP 头 | `Authorization` |
| `formData` | 表单数据 | 文件上传 |

**示例：**

```go
// @Param page query int false "页码"           // ?page=1
// @Param id path int true "用户ID"             // /users/{id}
// @Param request body dto.LoginRequest true "登录请求"  // POST body
// @Param Authorization header string true "Bearer token" // Header
```

### 4.4 @Failure 错误码说明

常见错误码及含义：

```go
// @Failure 400 {object} response.Response "参数错误"
// @Failure 401 {object} response.Response "未授权或token无效"
// @Failure 403 {object} response.Response "无权限访问"
// @Failure 404 {object} response.Response "资源不存在"
// @Failure 500 {object} response.Response "服务器内部错误"
```

---

## 规则 5：项目结构约定

### 5.1 目录结构

```
internal/
├── api/
│   ├── handler/          # Handler 层（本规范适用）
│   │   ├── auth_handler.go
│   │   ├── user_handler.go
│   │   └── admin_handler.go
│   ├── middleware/       # 中间件
│   └── router/           # 路由注册
├── model/
│   ├── dto/              # DTO 层（本规范适用）
│   │   ├── auth.go
│   │   └── user.go
│   └── entity/           # 数据库实体
└── service/              # 业务逻辑层
```

### 5.2 命名约定

- Handler 文件：`{module}_handler.go`
- DTO 文件：`{module}.go`
- Handler 结构体：`{Module}Handler`
- 构造函数：`New{Module}Handler`

---

## 规则 6：生成 Swagger 文档

### 6.1 安装 swag

```bash
go install github.com/swaggo/swag/cmd/swag@latest
```

### 6.2 在 main.go 添加注解

```go
package main

import (
    _ "github.com/你的项目/docs"  // 导入生成的 docs
    swaggerFiles "github.com/swaggo/files"
    ginSwagger "github.com/swaggo/gin-swagger"
)

// @title           项目名称 API
// @version         1.0
// @description     项目描述
// @termsOfService  http://swagger.io/terms/

// @contact.name   API Support
// @contact.url    http://www.swagger.io/support
// @contact.email  support@swagger.io

// @license.name  Apache 2.0
// @license.url   http://www.apache.org/licenses/LICENSE-2.0.html

// @host      localhost:8080
// @BasePath  /api/v1

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and JWT token.

func main() {
    r := gin.Default()
    
    // Swagger 路由
    r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
    
    // ... 其他路由 ...
}
```

### 6.3 生成文档

```bash
# 在项目根目录执行
swag init -g cmd/server/main.go

# 或者指定输出目录
swag init -g cmd/server/main.go -o ./docs
```

### 6.4 访问文档

启动服务后访问：

```
http://localhost:8080/swagger/index.html
```

### 6.5 常见问题

**问题 1：DTO 类型找不到**

```bash
# 解决：确保 swag init 能扫描到所有 DTO 文件
swag init -g cmd/server/main.go --parseDependency --parseInternal
```

**问题 2：分页响应显示不正确**

```go
// 确保 PageResponse 结构体有正确的 JSON tag
type PageResponse struct {
    Total    int64       `json:"total"`
    Page     int         `json:"page"`
    PageSize int         `json:"page_size"`
    List     interface{} `json:"list"`
}
```

---

## 自检清单

修改代码后，请逐项确认：

- [ ] 新增/修改的 DTO struct 有中文注释行
- [ ] 新增/修改的 DTO 字段全部有行尾中文注释
- [ ] 枚举字段列出了所有可选值（如：`状态：0=待支付 1=已支付`）
- [ ] 金额字段标注了币种（如：`余额(USDT)`）
- [ ] Handler 方法有完整 Swagger 注解
- [ ] @Tags 使用了正确前缀（用户端：中文，管理端：`admin-`）
- [ ] @Success 类型与实际响应方法匹配
  - `SuccessWithPage` → `PageResponse{list=[]dto.Xxx}`
  - `Success` 返回数组 → `[]dto.Xxx`
  - `Success` 返回对象 → `dto.Xxx`
- [ ] @Router 路径与 router 注册的一致
- [ ] @Security BearerAuth 在需要认证时添加
- [ ] @Param 参数类型、位置、必填正确
- [ ] @Failure 包含了所有可能的错误码（400/401/404/500）
- [ ] 运行 `swag init` 生成文档无错误
- [ ] 访问 Swagger UI 确认接口显示正确

---

## 完整示例

### DTO 定义（dto/user.go）

```go
package dto

// LoginRequest 登录请求
type LoginRequest struct {
    Username string `json:"username" binding:"required"` // 用户名
    Password string `json:"password" binding:"required"` // 密码
}

// LoginResponse 登录响应
type LoginResponse struct {
    Token  string `json:"token"`   // JWT token
    UserID uint   `json:"user_id"` // 用户ID
}

// OrderListRequest 订单列表请求
type OrderListRequest struct {
    Page   int    `form:"page" binding:"omitempty,min=1"`         // 页码
    Size   int    `form:"size" binding:"omitempty,min=1,max=100"` // 每页数量
    Status *int8  `form:"status"`                                  // 状态：0=待支付 1=已支付 2=已发货 3=已完成
}

// OrderResponse 订单响应
type OrderResponse struct {
    ID       uint   `json:"id"`       // 订单ID
    OrderNo  string `json:"order_no"` // 订单号
    Amount   string `json:"amount"`   // 金额(USD)
    Status   int8   `json:"status"`   // 状态：0=待支付 1=已支付 2=已发货 3=已完成
}
```

### Handler 定义（handler/order_handler.go）

```go
package handler

import (
    "github.com/gin-gonic/gin"
    "yourproject/internal/model/dto"
    "yourproject/pkg/response"
)

// OrderHandler 订单处理器
type OrderHandler struct {
    orderService service.OrderService
}

// NewOrderHandler 创建订单处理器实例
func NewOrderHandler(orderService service.OrderService) *OrderHandler {
    return &OrderHandler{orderService: orderService}
}

// Login 用户登录
// @Summary 用户登录
// @Description 使用用户名和密码登录系统
// @Tags 认证
// @Accept json
// @Produce json
// @Param request body dto.LoginRequest true "登录请求"
// @Success 200 {object} response.Response{data=dto.LoginResponse}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/auth/login [post]
func (h *OrderHandler) Login(c *gin.Context) {
    var req dto.LoginRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "Invalid parameters")
        return
    }
    
    loginResp, err := h.orderService.Login(&req)
    if err != nil {
        response.Error(c, err)
        return
    }
    
    response.Success(c, loginResp)
}

// GetOrderList 获取订单列表
// @Summary 获取订单列表（管理端）
// @Description 分页查询订单列表，支持按状态筛选
// @Tags admin-订单
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码，默认1"
// @Param size query int false "每页数量，默认20"
// @Param status query int false "状态：0=待支付 1=已支付 2=已发货 3=已完成"
// @Success 200 {object} response.Response{data=response.PageResponse{list=[]dto.OrderResponse}}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/admin/orders [get]
func (h *OrderHandler) GetOrderList(c *gin.Context) {
    var req dto.OrderListRequest
    if err := c.ShouldBindQuery(&req); err != nil {
        response.BadRequest(c, "Invalid parameters")
        return
    }
    
    orders, total, err := h.orderService.GetOrderList(&req)
    if err != nil {
        response.Error(c, err)
        return
    }
    
    response.SuccessWithPage(c, orders, total, req.Page, req.Size)
}
```

---

## 参考资源

- [Swagger 官方文档](https://swagger.io/docs/)
- [swaggo/swag GitHub](https://github.com/swaggo/swag)
- [Gin Swagger 中间件](https://github.com/swaggo/gin-swagger)
- [Swagger 注解说明](https://github.com/swaggo/swag#declarative-comments-format)

---

**维护者：** Backend Team  
**最后更新：** 2024-12
