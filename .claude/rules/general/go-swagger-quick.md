# Go Swagger 快速参考

## 🎯 核心要点

### 1. DTO 注释（必需）
```go
// LoginRequest 登录请求
type LoginRequest struct {
    Username string `json:"username"` // 用户名
    Password string `json:"password"` // 密码
}
```

### 2. 枚举字段（列出所有值）
```go
Status int8 `json:"status"` // 状态：0=待支付 1=已支付 2=已完成
```

### 3. 金额字段（标注币种）
```go
Amount decimal.Decimal `json:"amount"` // 金额(USD)
```

### 4. Tags 规范
- 用户端：`@Tags 认证`
- 管理端：`@Tags admin-认证`

### 5. Success 响应类型
```go
// 分页
// @Success 200 {object} response.Response{data=response.PageResponse{list=[]dto.Order}}

// 数组
// @Success 200 {object} response.Response{data=[]dto.Order}

// 对象
// @Success 200 {object} response.Response{data=dto.Order}

// 无数据
// @Success 200 {object} response.Response
```

## 📋 完整模板

```go
// MethodName 方法描述
// @Summary 一句话摘要
// @Description 详细说明
// @Tags 模块名
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param name location type required "description"
// @Success 200 {object} response.Response{data=dto.XXX}
// @Failure 400 {object} response.Response
// @Failure 401 {object} response.Response
// @Failure 500 {object} response.Response
// @Router /api/v1/xxx [method]
func (h *Handler) MethodName(c *gin.Context) {
    // 实现
}
```

## 🚀 生成文档

```bash
# 安装工具
go install github.com/swaggo/swag/cmd/swag@latest

# 生成文档
swag init -g cmd/server/main.go --parseDependency --parseInternal

# 访问
http://localhost:8080/swagger/index.html
```

## ✅ 自检清单

- [ ] DTO struct 有中文注释
- [ ] 所有字段有行尾注释
- [ ] 枚举列出所有值
- [ ] 金额标注币种
- [ ] Tags 前缀正确
- [ ] Success 类型匹配
- [ ] 需要认证时加 @Security
- [ ] Router 路径正确
