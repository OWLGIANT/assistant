---
paths:
  - "backend/migrations/**/*.sql"
  - "backend/internal/store/**/*.go"
---

# PostgreSQL 与 SQLite

- PostgreSQL 向量运算符和全文检索依赖相应数据库支持。SQLite 分支需有独立实现。测试分别断言向量与关键词候选数，避免单通道故障被融合结果掩盖。
- 检查迁移顺序、存量行默认值、空值、唯一性和回滚影响。含权限的 OR 条件使用括号，作用于每个召回分支。
- 对热点 SQL 先收集查询计划和数据量。EXPLAIN ANALYZE 会执行语句，不能在生产环境随意对写语句使用。
