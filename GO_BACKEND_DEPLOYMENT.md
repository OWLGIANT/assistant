# Go 后端删除功能部署指南

## 📝 实现总结

已为 Go 后端（`backend-go/`）添加完整的删除历史对话功能。

---

## 🔧 实现的文件

### 1. Store 层（`internal/store/session.go`）
添加了两个删除方法：
- **`DeleteChatSession(sessionID, userID string) (bool, error)`**
  - 删除单个会话及其所有消息
  - 校验用户归属
  - 使用事务保证原子性
  
- **`DeleteChatSessionsBatch(sessionIDs []string, userID string) (int64, error)`**
  - 批量删除会话
  - 只删除属于该用户的会话
  - 返回实际删除数量

### 2. Service 层（`internal/services/chat_service.go`）
添加了两个业务方法：
- **`DeleteSession(sessionID, userID string) (bool, error)`**
  - 删除单个会话，校验归属后返回是否成功
  
- **`DeleteSessionsBatch(sessionIDs []string, userID string) (int64, error)`**
  - 批量删除会话，返回实际删除数量

### 3. Handler 层（`internal/handlers/chat.go`）
添加了两个 HTTP 接口：
- **`DeleteSession(c *gin.Context)`** - DELETE `/chat/sessions/:session_id`
- **`DeleteSessionsBatch(c *gin.Context)`** - POST `/chat/sessions/delete`

### 4. Router 层（`internal/router/chat.go`）
注册了删除路由：
- `v1.DELETE("/chat/sessions/:session_id", h.DeleteSession)`
- `v1.POST("/chat/sessions/delete", h.DeleteSessionsBatch)`

---

## 🚀 部署步骤

### 1. 重新编译 Go 后端
```bash
cd backend-go

# 编译
go build -o bin/server cmd/server/main.go

# 或使用 make（如果有 Makefile）
make build
```

### 2. 重启服务
```bash
# 停止当前运行的 Go 后端服务
# 然后启动新编译的版本

./bin/server

# 或使用 make
make run
```

### 3. 验证 API
访问 Swagger 文档确认新路由：
```
http://your-server:port/swagger/index.html
```

查找：
- `DELETE /api/v1/chat/sessions/{session_id}`
- `POST /api/v1/chat/sessions/delete`

---

## 📋 API 文档

### DELETE /api/v1/chat/sessions/{session_id}
删除单个会话

**路径参数**:
- `session_id` (string, required): 会话ID

**查询参数**:
- `user_id` (string, required): 用户ID

**响应示例**:
```json
{
  "success": true
}
```

**错误响应**:
- `404` - 会话不存在
- `503` - LLM未配置

---

### POST /api/v1/chat/sessions/delete
批量删除会话

**请求体**:
```json
{
  "session_ids": ["sess_1", "sess_2", "sess_3"],
  "user_id": "user_123"
}
```

**响应示例**:
```json
{
  "deleted_count": 3
}
```

**错误响应**:
- `400` - 参数错误
- `503` - LLM未配置

---

## 🧪 测试命令

### 测试单个删除
```bash
curl -X DELETE "http://localhost:8080/api/v1/chat/sessions/sess_test123?user_id=test_user"
```

### 测试批量删除
```bash
curl -X POST "http://localhost:8080/api/v1/chat/sessions/delete" \
  -H "Content-Type: application/json" \
  -d '{
    "session_ids": ["sess_1", "sess_2"],
    "user_id": "test_user"
  }'
```

---

## ✨ 功能特性

### 安全性
- ✅ 所有删除操作都校验用户归属
- ✅ 使用 GORM 事务保证数据一致性
- ✅ 先删除关联消息，再删除会话
- ✅ 防止跨用户删除

### 错误处理
- ✅ 用户ID为空时返回 404
- ✅ 会话不存在时返回 404
- ✅ 数据库错误时返回 500
- ✅ LLM未配置时返回 503

### 性能优化
- ✅ 批量删除使用 `IN` 查询
- ✅ 一次事务完成所有操作
- ✅ 先查询有效ID，减少无效删除

---

## 🔄 与 Python 后端的一致性

Go 后端的实现与 Python 后端保持完全一致：

| 功能 | Python 后端 | Go 后端 | 状态 |
|------|------------|---------|------|
| 删除单个会话 | ✅ | ✅ | 一致 |
| 批量删除会话 | ✅ | ✅ | 一致 |
| 用户归属校验 | ✅ | ✅ | 一致 |
| 事务保证 | ✅ | ✅ | 一致 |
| 错误处理 | ✅ | ✅ | 一致 |
| API 路径 | ✅ | ✅ | 一致 |
| 请求/响应格式 | ✅ | ✅ | 一致 |

---

## 🎯 Swagger 注解

所有接口都已添加完整的 Swagger 注解：
- `@Summary` - 接口摘要
- `@Description` - 详细描述
- `@Tags` - 分组标签
- `@Accept` - 接受的内容类型
- `@Produce` - 返回的内容类型
- `@Param` - 参数说明
- `@Success` - 成功响应
- `@Failure` - 失败响应
- `@Router` - 路由路径

运行 `swag init` 重新生成文档：
```bash
cd backend-go
swag init -g cmd/server/main.go
```

---

## ✅ 完成检查清单

- [x] Store 层添加删除方法
- [x] Service 层添加业务逻辑
- [x] Handler 层添加 HTTP 接口
- [x] Router 层注册路由
- [x] 添加 Swagger 注解
- [x] 错误处理完善
- [x] 事务保证数据一致性
- [ ] 重新编译 Go 后端
- [ ] 重启 Go 后端服务
- [ ] 验证 Swagger 文档
- [ ] 测试 API 功能

---

## 🐛 故障排查

### 编译错误
```bash
# 检查依赖
go mod tidy

# 重新编译
go build -o bin/server cmd/server/main.go
```

### 路由 404
- 确认服务已重启
- 检查 Swagger 文档是否显示新路由
- 确认路由路径拼写正确

### 数据库错误
- 检查数据库连接
- 确认表结构正确
- 查看服务日志

---

## 📚 相关文档

- [Go Router 规范](../.claude/rules/go-router.md)
- [Go Swagger 规范](../.claude/rules/go-swagger.md)
- [Store 层规范](../.claude/rules/store.md)

---

**更新时间**: 2024-12-23  
**维护者**: Backend Team
