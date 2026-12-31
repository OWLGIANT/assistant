---
paths:
  - "backend/pkg/{knowledge,rag}/**/*.go"
  - "backend/internal/{services,store}/{knowledge*,evaluation*}.go"
  - "frontend/src/pages/knowledge/**/*"
---

# 知识库与评测

- 保留自动范围、明确空范围和指定库的语义。向量、关键词、图谱、父级扩展、目录和表格均应检查范围与有效期。
- 修改切分、标题编码或向量模型时说明存量索引是否需重建，片段标注是否失效。图谱、视觉和重排涉及外部服务时标明启用条件。
- 区分初始检索、独立子查询、依赖证据的后续检索。评测固定配置与语料，零分保留，未标注不参与均值。固定路径回放和模型自主寻路分别报告。
