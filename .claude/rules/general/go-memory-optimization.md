---
paths:
  - "backend/pkg/knowledge/ingest/**/*.go"
  - "backend/pkg/llm/**/*.go"
  - "backend/**/*_bench_test.go"
---

# 大输入与内存

按输入规模设置读取和解压上限，关闭文件及响应体。长流支持取消，缓存设容量或失效策略。优先复用客户端和批量接口。预分配、池化、调整 GC 等优化须用基准或剖析验证收益。
