---
name: database-reference
description: "在设计数据库索引、SQL 迁移、GORM 查询或分析 PostgreSQL 执行计划时使用。"
---

# 存储层专项检查

先看 backend/internal/store/store.go、go.mod 和迁移确定实际驱动。开发与测试关注 SQLite，生产路径核对 PostgreSQL/pgvector。仅出现间接依赖不足以证明服务使用对应数据库。

- 跟踪操作的用户范围、事务、并发写冲突、过滤与索引。检查是否先取存在性再读取同一记录，是否有逐行取关联数据。
- 对照 SQLite 和 PostgreSQL 的 SQL、扫描类型、空值、向量与全文检索行为。优先用临时数据做回归。
- PostgreSQL 专项才按需查阅 [长篇参考](references/database-postgres.md)，样例不是本项目的数据库配置。MySQL 和 Redis 专项可查 `.claude/rules/general/database-mysql.md` 与 `.claude/rules/general/database-redis.md`。未经授权不执行生产 SQL。
