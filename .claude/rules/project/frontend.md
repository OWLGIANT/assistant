---
paths:
  - "frontend/src/**/*.{ts,tsx,css}"
---

# React 前端

- 先查路由、页面、store、services、types 和现有组件。普通请求复用 http.ts，流式请求沿用 chat.ts。API 基址来自 config/env.ts。
- 遵循现有主题变量、语言切换和键盘操作。异步页面覆盖加载、空、错误、重试与重复提交；切换用户、会话或知识库后忽略迟到响应。
- Vitest 覆盖状态与交互，真实浏览器验证布局和焦点。构建与单测无法证明移动端无溢出。
