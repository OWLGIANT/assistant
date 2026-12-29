# Swagger API 文档

本项目已为所有 API 接口添加了完整的 Swagger 注解，可以自动生成 API 文档。

## 安装 swag 工具

```bash
go install github.com/swaggo/swag/cmd/swag@latest
```

确保 `$GOPATH/bin` 或 `$GOBIN` 在你的 PATH 中。

## 生成 Swagger 文档

在项目根目录执行：

```bash
swag init -g cmd/server/main.go --parseDependency --parseInternal --output ./docs
```

参数说明：
- `-g cmd/server/main.go`：指定包含 Swagger 总注释的主文件
- `--parseDependency`：解析依赖包中的类型定义
- `--parseInternal`：解析 internal 包
- `--output ./docs`：输出目录（默认为 ./docs）

生成的文件：
- `docs/docs.go`：Swagger 文档的 Go 代码
- `docs/swagger.json`：JSON 格式的 Swagger 规范
- `docs/swagger.yaml`：YAML 格式的 Swagger 规范

## 在代码中集成 Swagger UI

### 1. 安装依赖

```bash
go get -u github.com/swaggo/gin-swagger
go get -u github.com/swaggo/files
```

### 2. 在 router.go 中添加 Swagger 路由

编辑 `internal/router/router.go`：

```go
package router

import (
    _ "github.com/OWLGIANT/assistant/docs"  // 导入生成的 docs
    swaggerFiles "github.com/swaggo/files"
    ginSwagger "github.com/swaggo/gin-swagger"
    // ... 其他导入
)

func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
    router := gin.Default()
    
    // ... 中间件配置 ...
    
    // Swagger 文档路由
    router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
    
    // ... 其他路由 ...
    
    return router
}
```

## 访问 Swagger UI

启动服务后，在浏览器中访问：

```
http://localhost:8080/swagger/index.html
```

## API 文档结构

### 标签（Tags）分类

所有接口按以下标签分类：

| Tag | 说明 | 接口数量 |
|-----|------|---------|
| 系统 | 健康检查、版本信息 | 4 |
| 用户 | 用户注册、登录、管理 | 5 |
| 聊天 | 对话、会话、问答 | 4 |
| 知识库 | 知识库管理、文档上传 | 25+ |
| 工具 | 工具配置管理 | 3 |
| 轨迹 | 运行轨迹查询 | 2 |

### 完整接口列表

#### 系统接口
```
GET  /                      # 根路径信息
GET  /health                # 健康检查
GET  /api/v1/ping           # Ping测试
GET  /api/v1/version        # 版本信息
```

#### 用户接口
```
POST   /api/v1/user/register      # 用户注册
POST   /api/v1/user/login         # 用户登录
GET    /api/v1/user/{user_id}     # 获取用户信息
PATCH  /api/v1/user/{user_id}     # 更新用户信息
DELETE /api/v1/user/{user_id}     # 删除用户
```

#### 聊天接口
```
POST /api/v1/chat/run                                        # 运行聊天（支持SSE流式）
GET  /api/v1/chat/sessions                                   # 获取会话列表
GET  /api/v1/chat/sessions/{session_id}/messages            # 获取会话消息
POST /api/v1/chat/questions/{question_id}/answer            # 回答问题并继续
```

#### 知识库接口
```
# 知识库 CRUD
GET    /api/v1/knowledge/bases                              # 获取知识库列表
POST   /api/v1/knowledge/bases                              # 创建知识库
PATCH  /api/v1/knowledge/bases/{knowledge_base_id}          # 更新知识库
DELETE /api/v1/knowledge/bases/{knowledge_base_id}          # 删除知识库

# 知识库绑定
PUT /api/v1/knowledge/sessions/{session_id}/knowledge-bases # 绑定会话知识库
GET /api/v1/knowledge/sessions/{session_id}/knowledge-bases # 获取会话知识库
GET /api/v1/knowledge/agents/{agent_id}/knowledge-bases     # 获取Agent知识库
PUT /api/v1/knowledge/agents/{agent_id}/knowledge-bases     # 绑定Agent知识库

# 配置管理
GET /api/v1/knowledge/ingest-defaults                       # 获取摄入默认参数
PUT /api/v1/knowledge/ingest-defaults                       # 保存摄入默认参数
GET /api/v1/knowledge/rag-settings                          # 获取RAG设置
PUT /api/v1/knowledge/rag-settings                          # 保存RAG设置
GET /api/v1/knowledge/runtime-info                          # 获取运行时信息

# 文档管理
GET    /api/v1/knowledge/documents                          # 获取文档列表
POST   /api/v1/knowledge/documents/upload                   # 上传文档
GET    /api/v1/knowledge/documents/{document_id}            # 获取文档详情
PUT    /api/v1/knowledge/documents/{document_id}            # 更新文档
PATCH  /api/v1/knowledge/documents/{document_id}/metadata   # 更新文档元数据
POST   /api/v1/knowledge/documents/{document_id}/retry      # 重试文档索引
DELETE /api/v1/knowledge/documents/{document_id}            # 删除文档
POST   /api/v1/knowledge/documents/{document_id}/reload-source # 重新加载文档源

# 功能接口
POST /api/v1/knowledge/ingest-preview                       # 预览文档切分
POST /api/v1/knowledge/retrieve-test                        # 测试知识检索
GET  /api/v1/knowledge/audit-logs                           # 获取审计日志
```

#### 工具接口
```
GET    /api/v1/tools               # 获取工具配置
PATCH  /api/v1/tools/config        # 更新工具配置
DELETE /api/v1/tools/config        # 重置工具配置
```

#### 轨迹接口
```
GET /api/v1/traces                 # 获取轨迹列表
GET /api/v1/traces/{run_id}        # 获取轨迹详情
```

## Swagger 注解规范

本项目遵循 `.claude/rules/go-swagger.md` 中定义的规范：

### 1. 完整的方法注解

```go
// MethodName 方法描述
// @Summary 一句话摘要
// @Description 详细说明
// @Tags 模块名
// @Accept json
// @Produce json
// @Param name location type required "description"
// @Success 200 {object} ResponseType
// @Failure 400 {object} map[string]string
// @Router /api/v1/xxx [method]
func (h *Handler) MethodName(c *gin.Context) {
    // 实现
}
```

### 2. DTO 字段注释

```go
// RequestType 请求描述
type RequestType struct {
    Field string `json:"field"` // 字段说明
}
```

### 3. 枚举字段注释

```go
Status int8 `json:"status"` // 状态：0=待处理 1=处理中 2=已完成
```

## 常见问题

### 1. 生成文档时找不到类型定义

**解决方案**：确保使用 `--parseDependency` 和 `--parseInternal` 参数。

### 2. Swagger UI 无法访问

**检查项**：
- 确认已导入 `_ "github.com/OWLGIANT/assistant/docs"`
- 确认已添加 Swagger 路由
- 确认服务正常启动

### 3. 文档更新不生效

**解决方案**：
```bash
# 重新生成文档
swag init -g cmd/server/main.go --parseDependency --parseInternal

# 重新编译运行
go run cmd/server/main.go
```

### 4. 自定义响应类型显示不正确

**解决方案**：
- 确保 DTO 类型有完整的字段注释
- 使用 `{object}` 而不是 `{string}` 来表示对象
- 对于 map 类型，使用 `map[string]interface{}` 或具体的结构体

## 自动化脚本

创建 `scripts/generate-docs.sh`：

```bash
#!/bin/bash
set -e

echo "Generating Swagger documentation..."
swag init -g cmd/server/main.go --parseDependency --parseInternal --output ./docs

echo "✅ Swagger docs generated successfully!"
echo "📝 Files created:"
echo "   - docs/docs.go"
echo "   - docs/swagger.json"
echo "   - docs/swagger.yaml"
echo ""
echo "🌐 Start the server and visit: http://localhost:8080/swagger/index.html"
```

使用：

```bash
chmod +x scripts/generate-docs.sh
./scripts/generate-docs.sh
```

## 持续集成

在 CI/CD 中添加文档生成检查：

```yaml
# .github/workflows/ci.yml
- name: Check Swagger docs
  run: |
    go install github.com/swaggo/swag/cmd/swag@latest
    swag init -g cmd/server/main.go --parseDependency --parseInternal
    git diff --exit-code docs/
```

## 相关资源

- [Swag GitHub](https://github.com/swaggo/swag)
- [Gin Swagger](https://github.com/swaggo/gin-swagger)
- [Swagger 规范](https://swagger.io/specification/)
- [项目 Swagger 规范](./.claude/rules/go-swagger.md)

---

**维护者：** Backend Team  
**最后更新：** 2024-12
