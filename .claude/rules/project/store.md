---
paths:
  - "backend/internal/store/**/*.go"
  - "backend/internal/models/**/*.go"
  - "backend/migrations/**/*.sql"
---

# GORM 和迁移

- 先读 `internal/store/store.go`、对应模型和已有迁移，区分 SQLite 自动迁移与 PostgreSQL 独立 SQL。模型字段、序列化和索引一起核对。
- 查询条件绑定参数，动态字段与排序走白名单。按用户与资源限定读取、更新和删除，检查错误和受影响行数。多表原子更新使用同一事务。
- 已需要完整记录时，直接查询并处理不存在，避免先 Has 再 Get。列表留意 N+1、无界预加载和二进制大字段。并发唯一性依赖数据库约束。
- 区分 nil、空列表、零分、未配置与 false。持久化、接口和前端回读都要测试。
