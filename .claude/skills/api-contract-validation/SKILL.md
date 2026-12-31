---
name: api-contract-validation
description: "排查接口对接、字段错位、登录态、流式 SSE 事件、上传或前后端类型不一致时使用。"
---

# 接口契约核对

1. 选定一个真实操作，从 frontend/src/services 的请求函数向上找调用处，向下追踪 internal/router、handlers、services、store。记录实际方法、最终路径、认证与请求体。
2. 默认前端基址 /api 与服务路径 /v1 拼接。核对 VITE_API_BASE_URL、Vite 代理与后端 API_V1_PREFIX，避免重复前缀。确认根级健康检查的例外。
3. 对照 JSON 标签、可选字段、null、空数组、false、0、错误码及响应包裹层。FormData 检查字段名和多文件。SSE 验证事件名、分片拼接、断开、取消与终态。
4. 例子：测评详情后端返回 run、report、results。检查 frontend/src/services/evaluation.ts 的归一化，再检查组件读取路径。聊天的 knowledge_base_ids 缺省与空数组分别测试。
5. 在 backend/ 运行 `go test ./internal/router ./internal/services`。在 frontend/ 运行 `npm test` 和 `npm run build`。按风险补契约测试。
6. 按“请求 → 实际响应 → 客户端消费 → 差异与证据”汇报，示例使用脱敏数据。
