---
paths:
  - "backend/internal/router/**/*.go"
  - "backend/internal/handlers/**/*.go"
---

# Gin 路由

- 从 `internal/router/router.go` 确认分组与认证。新接口沿用模块注册函数。默认 API 前缀 /api/v1，健康检查另有根路径。
- 从登录上下文取得身份，涉及具体资源再次校验所有权或可见性。请求中的 user_id 不能覆盖登录身份。
- 对照前端请求方法、路由参数、错误结构及流式事件。更新现有认证和业务测试，覆盖越权、非法输入和空结果。
