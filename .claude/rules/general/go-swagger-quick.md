---
paths:
  - "backend/internal/handlers/**/*.go"
  - "backend/cmd/server/main.go"
---

# API 文档

修改已有 Swagger 接口时同步参数、认证、状态码及实际响应结构。区分普通 JSON、multipart 和 SSE。核对路由前缀，避免重复拼接。只有任务需要生成产物时才检查 `backend/scripts/generate-docs.sh`，它在缺少 swag 时会联网安装工具。
