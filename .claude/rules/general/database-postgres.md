# PostgreSQL 数据库设计与开发规范

> 参考来源：[PostgreSQL Best Practices](https://github.com/postgres), [Alibaba PostgreSQL规范](https://github.com/digoal/blog), [Awesome PostgreSQL](https://github.com/dhamaniasad/awesome-postgres)

---

## 📋 目录

1. [命名规范](#命名规范)
2. [表设计规范](#表设计规范)
3. [字段设计规范](#字段设计规范)
4. [索引设计规范](#索引设计规范)
5. [SQL 编写规范](#sql-编写规范)
6. [事务处理规范](#事务处理规范)
7. [锁使用规范](#锁使用规范)
8. [性能优化规范](#性能优化规范)

---

## 1. 命名规范

### 1.1 表名

```sql
-- ✅ 正确：小写 + 下划线，复数形式
users
chat_sessions
background_tasks
knowledge_base_documents

-- ❌ 错误：驼峰、单数、大写
UserInfo
user
USERS
```

**规则**：
- 全部小写，使用下划线分隔
- 使用复数形式（`users` 而不是 `user`）
- 见名知意，不使用缩写（除非是通用缩写如 `id`）
- 中间表使用两个表名组合：`user_roles`

---

### 1.2 字段名

```sql
-- ✅ 正确
user_id
created_at
is_active
email_address

-- ❌ 错误
userId          -- 驼峰
create_time     -- 不一致（应该用 created_at）
active          -- 布尔值缺少 is_ 前缀
```

**规则**：
- 全部小写，下划线分隔
- 布尔值字段：`is_`, `has_`, `can_`, `should_` 前缀
- 时间字段：统一使用 `_at` 后缀（`created_at`, `updated_at`）
- 外键：使用 `关联表单数_id`（如 `user_id`, `session_id`）

---

### 1.3 索引名

```sql
-- ✅ 正确
idx_users_email                    -- 普通索引
idx_users_created_at_status        -- 复合索引
uniq_users_email                   -- 唯一索引
pk_users                           -- 主键
fk_sessions_user_id                -- 外键

-- ❌ 错误
index_1
users_email_idx
```

**规则**：
- 格式：`类型_表名_字段名[_字段名]`
- 类型前缀：
  - `idx_` - 普通索引
  - `uniq_` - 唯一索引
  - `pk_` - 主键（通常自动命名）
  - `fk_` - 外键

---

## 2. 表设计规范

### 2.1 主键设计

```sql
-- ✅ 推荐：UUID (适合分布式)
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT NOW()
);

-- ✅ 可选：自增 ID (适合单机)
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    created_at TIMESTAMP DEFAULT NOW()
);

-- ❌ 错误：业务字段做主键
CREATE TABLE users (
    email VARCHAR(255) PRIMARY KEY,  -- 业务字段不应该做主键
    name VARCHAR(100)
);
```

**规则**：
- 优先使用 `UUID`（分布式友好，无法推测总量）
- 单机小表可用 `BIGSERIAL`（自增，性能更好）
- 主键字段统一命名为 `id`
- 不使用业务字段做主键

---

### 2.2 时间戳字段

```sql
-- ✅ 正确：统一使用 TIMESTAMP
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP  -- 软删除字段，可为 NULL
);

-- 自动更新 updated_at
CREATE OR REPLACE FUNCTION update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_update_users_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at();
```

**规则**：
- 时间类型使用 `TIMESTAMP`（带时区信息）
- 必备字段：`created_at`, `updated_at`
- 软删除：使用 `deleted_at`（非空表示已删除）
- 使用触发器自动更新 `updated_at`

---

### 2.3 软删除设计

```sql
-- ✅ 推荐：使用 deleted_at
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL,
    deleted_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT NOW()
);

-- 创建部分索引（只索引未删除的记录）
CREATE INDEX idx_users_email ON users(email) WHERE deleted_at IS NULL;

-- 查询时过滤已删除
SELECT * FROM users WHERE deleted_at IS NULL;

-- ❌ 错误：使用 is_deleted 布尔值
CREATE TABLE users (
    id UUID PRIMARY KEY,
    email VARCHAR(255),
    is_deleted BOOLEAN DEFAULT FALSE  -- 不推荐
);
```

**规则**：
- 使用 `deleted_at TIMESTAMP` 而不是 `is_deleted BOOLEAN`
- 优点：记录删除时间，支持恢复
- 创建部分索引优化查询

---

### 2.4 JSON 字段使用

```sql
-- ✅ 正确：适度使用 JSONB
CREATE TABLE chat_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL,
    content TEXT NOT NULL,
    metadata JSONB,  -- 非结构化元数据
    created_at TIMESTAMP DEFAULT NOW()
);

-- 为 JSONB 字段创建 GIN 索引
CREATE INDEX idx_messages_metadata ON chat_messages USING GIN(metadata);

-- 查询 JSONB
SELECT * FROM chat_messages WHERE metadata @> '{"type": "user"}';

-- ❌ 错误：滥用 JSONB 存储核心字段
CREATE TABLE users (
    id UUID PRIMARY KEY,
    data JSONB  -- ❌ 不要把所有字段都塞进 JSONB
);
```

**规则**：
- JSONB 适用于：非结构化数据、扩展字段、配置信息
- 核心业务字段必须单独列出（方便索引和查询）
- 为 JSONB 创建 GIN 索引提升查询性能
- 使用 `@>` 操作符查询 JSONB 包含关系

---

## 3. 字段设计规范

### 3.1 字段类型选择

| 数据类型 | 使用场景 | 示例 |
|---------|---------|------|
| `UUID` | 主键、唯一标识 | `id`, `user_id` |
| `VARCHAR(n)` | 变长字符串 | `email VARCHAR(255)` |
| `TEXT` | 长文本 | `content TEXT` |
| `INTEGER` | 整数 | `age INTEGER` |
| `BIGINT` | 大整数 | `token_count BIGINT` |
| `DECIMAL(p,s)` | 精确小数（金额） | `amount DECIMAL(10,2)` |
| `BOOLEAN` | 布尔值 | `is_active BOOLEAN` |
| `TIMESTAMP` | 时间戳 | `created_at TIMESTAMP` |
| `JSONB` | JSON 数据 | `metadata JSONB` |

**规则**：
- 字符串长度预估：短字符串 `VARCHAR(100)`，中等 `VARCHAR(255)`，长文本 `TEXT`
- 金额必须用 `DECIMAL` 而不是 `FLOAT`（避免精度问题）
- 枚举值用 `VARCHAR` + `CHECK` 约束，而不是 `ENUM` 类型（灵活性更好）

---

### 3.2 字段约束

```sql
-- ✅ 正确：完整的约束
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    username VARCHAR(50) NOT NULL,
    age INTEGER CHECK (age >= 0 AND age <= 150),
    status VARCHAR(20) NOT NULL DEFAULT 'active' 
        CHECK (status IN ('active', 'inactive', 'suspended')),
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- ❌ 错误：缺少约束
CREATE TABLE users (
    id UUID,
    email VARCHAR(255),  -- 缺少 NOT NULL
    age INTEGER          -- 缺少范围检查
);
```

**规则**：
- 必须字段加 `NOT NULL`
- 唯一字段加 `UNIQUE`
- 枚举值用 `CHECK` 约束
- 数值范围用 `CHECK` 约束
- 提供合理的 `DEFAULT` 值

---

## 4. 索引设计规范

### 4.1 索引创建原则

```sql
-- ✅ 正确：为常用查询创建索引
CREATE INDEX idx_users_email ON users(email);
CREATE INDEX idx_sessions_user_created ON chat_sessions(user_id, created_at);

-- WHERE 条件中的列
CREATE INDEX idx_tasks_status ON background_tasks(status) WHERE deleted_at IS NULL;

-- JOIN 关联的外键
CREATE INDEX idx_sessions_user_id ON chat_sessions(user_id);

-- ORDER BY 的列
CREATE INDEX idx_messages_created ON chat_messages(created_at DESC);

-- ❌ 错误：过度索引
CREATE INDEX idx_users_id ON users(id);  -- 主键自动有索引，不需要重复
CREATE INDEX idx_users_name ON users(name);  -- 如果从不按 name 查询，不需要
```

**规则**：
- WHERE 条件中的列必须有索引
- JOIN 的外键列必须有索引
- ORDER BY / GROUP BY 的列考虑索引
- 不要为低基数列（如性别）创建单列索引
- 单表索引数量不超过 5-6 个

---

### 4.2 复合索引顺序

```sql
-- ✅ 正确：等值查询列在前，范围查询列在后
CREATE INDEX idx_tasks_user_status_created 
    ON background_tasks(user_id, status, created_at);

-- 适用查询：
SELECT * FROM background_tasks 
WHERE user_id = ? AND status = ? AND created_at > ?;

-- ❌ 错误：范围查询列在前
CREATE INDEX idx_tasks_created_user 
    ON background_tasks(created_at, user_id);  -- 顺序不合理
```

**规则**：
- 等值查询（=）的列放前面
- 范围查询（>, <, BETWEEN）的列放后面
- 区分度高的列放前面
- 遵循「最左前缀原则」

---

### 4.3 部分索引（Partial Index）

```sql
-- ✅ 推荐：为常用查询条件创建部分索引
CREATE INDEX idx_tasks_pending 
    ON background_tasks(created_at) 
    WHERE status = 'pending' AND deleted_at IS NULL;

-- 适用查询：
SELECT * FROM background_tasks 
WHERE status = 'pending' AND deleted_at IS NULL 
ORDER BY created_at;
```

**规则**：
- 针对频繁查询的特定条件创建部分索引
- 减少索引大小，提升性能
- 适用于软删除表（`WHERE deleted_at IS NULL`）

---

### 4.4 表达式索引

```sql
-- ✅ 正确：为计算列创建索引
CREATE INDEX idx_users_lower_email 
    ON users(LOWER(email));

-- 适用查询：
SELECT * FROM users WHERE LOWER(email) = 'user@example.com';
```

**规则**：
- 查询中使用函数时，需要创建表达式索引
- 常见场景：大小写不敏感搜索、JSON 字段提取

---

## 5. SQL 编写规范

### 5.1 SELECT 查询

```sql
-- ✅ 正确：明确列出字段
SELECT id, email, created_at 
FROM users 
WHERE status = 'active';

-- ❌ 错误：SELECT *
SELECT * FROM users;  -- 返回所有字段，浪费网络和内存
```

**规则**：
- 避免 `SELECT *`，明确列出需要的字段
- 大表分页使用 `LIMIT` + `OFFSET` 或游标
- 复杂查询使用 CTE（`WITH`）提升可读性

---

### 5.2 分页查询

```sql
-- ✅ 推荐：游标分页（适合大数据量）
SELECT id, email, created_at 
FROM users 
WHERE id > ? 
ORDER BY id 
LIMIT 20;

-- ✅ 可选：OFFSET 分页（适合小数据量）
SELECT id, email, created_at 
FROM users 
ORDER BY created_at DESC 
LIMIT 20 OFFSET 100;

-- ❌ 错误：大 OFFSET
SELECT * FROM users LIMIT 20 OFFSET 100000;  -- 性能差
```

**规则**：
- 大数据量使用游标分页（WHERE id > ?）
- 小数据量可用 OFFSET
- 避免 OFFSET 超过 10000

---

### 5.3 JOIN 使用

```sql
-- ✅ 正确：使用 INNER JOIN 明确关联
SELECT u.id, u.email, s.created_at
FROM users u
INNER JOIN chat_sessions s ON u.id = s.user_id
WHERE u.status = 'active';

-- ❌ 错误：隐式 JOIN
SELECT u.id, u.email, s.created_at
FROM users u, chat_sessions s
WHERE u.id = s.user_id;  -- 不推荐，容易出错
```

**规则**：
- 使用显式 JOIN（INNER / LEFT / RIGHT）
- 小表驱动大表
- JOIN 的字段必须有索引

---

### 5.4 子查询优化

```sql
-- ✅ 推荐：使用 EXISTS
SELECT id, email 
FROM users u
WHERE EXISTS (
    SELECT 1 FROM chat_sessions s 
    WHERE s.user_id = u.id
);

-- ❌ 不推荐：使用 IN + 子查询
SELECT id, email 
FROM users 
WHERE id IN (SELECT user_id FROM chat_sessions);
```

**规则**：
- `EXISTS` 比 `IN` 性能更好
- 避免在 WHERE 中使用标量子查询
- 能用 JOIN 就不用子查询

---

## 6. 事务处理规范

### 6.1 事务使用原则

```sql
-- ✅ 正确：事务范围最小化
BEGIN;
UPDATE accounts SET balance = balance - 100 WHERE id = 1;
UPDATE accounts SET balance = balance + 100 WHERE id = 2;
COMMIT;

-- ❌ 错误：事务包含外部调用
BEGIN;
UPDATE accounts SET balance = balance - 100 WHERE id = 1;
-- 调用外部 API（耗时）❌
-- 写入日志文件 ❌
COMMIT;
```

**规则**：
- 事务范围尽量小，只包含数据库操作
- 不在事务中调用外部服务（HTTP、RPC）
- 不在事务中做复杂计算
- 避免长事务（超过 1 秒）

---

### 6.2 隔离级别

```sql
-- PostgreSQL 默认：READ COMMITTED（读已提交）

-- 需要可重复读时：
BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ;
SELECT * FROM accounts WHERE id = 1;
-- 再次读取结果一致
COMMIT;

-- 需要串行化时（慎用）：
BEGIN TRANSACTION ISOLATION LEVEL SERIALIZABLE;
-- ...
COMMIT;
```

**规则**：
- 默认使用 `READ COMMITTED`
- 需要一致性读时用 `REPEATABLE READ`
- 避免使用 `SERIALIZABLE`（性能差，易死锁）

---

### 6.3 乐观锁

```sql
-- ✅ 推荐：使用版本号实现乐观锁
CREATE TABLE accounts (
    id UUID PRIMARY KEY,
    balance DECIMAL(10,2),
    version INTEGER DEFAULT 0
);

-- 更新时检查版本号
UPDATE accounts 
SET balance = balance - 100, version = version + 1
WHERE id = ? AND version = ?
RETURNING *;

-- 如果 affected_rows = 0，说明冲突，需要重试
```

**规则**：
- 读多写少的场景使用乐观锁
- 添加 `version` 字段
- 更新失败时重试

---

## 7. 锁使用规范

### 7.1 行锁

```sql
-- ✅ 正确：显式加行锁
BEGIN;
SELECT * FROM accounts WHERE id = 1 FOR UPDATE;
-- 更新操作
UPDATE accounts SET balance = balance - 100 WHERE id = 1;
COMMIT;

-- FOR UPDATE NOWAIT（不等待，立即失败）
SELECT * FROM accounts WHERE id = 1 FOR UPDATE NOWAIT;
```

**规则**：
- SELECT FOR UPDATE 用于防止并发修改
- 锁定最少的行
- 锁定时间最短
- 使用 `NOWAIT` 或 `SKIP LOCKED` 避免阻塞

---

### 7.2 避免死锁

```sql
-- ✅ 正确：统一加锁顺序
BEGIN;
-- 总是按 ID 顺序加锁
SELECT * FROM accounts WHERE id IN (1, 2) ORDER BY id FOR UPDATE;
COMMIT;

-- ❌ 错误：加锁顺序不一致
-- 事务 A：先锁 id=1，再锁 id=2
-- 事务 B：先锁 id=2，再锁 id=1
-- 可能死锁
```

**规则**：
- 统一加锁顺序
- 一次性加锁（避免多次加锁）
- 设置锁超时：`SET lock_timeout = '5s';`

---

## 8. 性能优化规范

### 8.1 慢查询优化

```sql
-- 1. 使用 EXPLAIN ANALYZE 分析
EXPLAIN ANALYZE
SELECT * FROM users WHERE email = 'test@example.com';

-- 2. 查看执行计划
-- Seq Scan（全表扫描）❌ → Index Scan（索引扫描）✅

-- 3. 创建缺失的索引
CREATE INDEX idx_users_email ON users(email);
```

**规则**：
- 查询超过 100ms 需要优化
- 使用 `EXPLAIN ANALYZE` 分析
- 避免全表扫描（Seq Scan）
- 创建合适的索引

---

### 8.2 批量操作

```sql
-- ✅ 推荐：批量插入
INSERT INTO users (email, name) VALUES
    ('user1@example.com', 'User 1'),
    ('user2@example.com', 'User 2'),
    ('user3@example.com', 'User 3');

-- 或使用 COPY（最快）
COPY users (email, name) FROM '/path/to/data.csv' CSV;

-- ❌ 错误：逐条插入
INSERT INTO users (email, name) VALUES ('user1@example.com', 'User 1');
INSERT INTO users (email, name) VALUES ('user2@example.com', 'User 2');
```

**规则**：
- 批量插入/更新，避免逐条操作
- 大批量数据使用 `COPY`
- 批量大小：500-1000 条

---

### 8.3 连接池配置

```
# 应用层连接池（如 Go pgx）
max_conns = 25           # 最大连接数
min_conns = 5            # 最小连接数
max_conn_lifetime = 1h   # 连接最大生命周期
max_conn_idle_time = 30m # 空闲连接超时
```

**规则**：
- 使用连接池，避免频繁创建连接
- max_conns = CPU 核数 * 2 + 磁盘数
- 设置连接超时和空闲超时

---

## 9. 安全规范

### 9.1 防止 SQL 注入

```go
// ✅ 正确：使用参数化查询
db.Query("SELECT * FROM users WHERE email = $1", email)

// ❌ 错误：拼接 SQL
query := "SELECT * FROM users WHERE email = '" + email + "'"
db.Query(query)
```

**规则**：
- 永远使用参数化查询
- 不拼接 SQL 字符串
- 验证用户输入

---

### 9.2 权限控制

```sql
-- 创建只读用户
CREATE USER readonly_user WITH PASSWORD 'secure_password';
GRANT CONNECT ON DATABASE assistant TO readonly_user;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO readonly_user;

-- 应用用户权限最小化
GRANT SELECT, INSERT, UPDATE, DELETE ON users TO app_user;
```

**规则**：
- 应用使用专用数据库用户
- 权限最小化原则
- 只读用户只给 SELECT 权限

---

## 10. 监控与维护

### 10.1 慢查询日志

```sql
-- postgresql.conf
log_min_duration_statement = 100  # 记录超过 100ms 的查询
log_statement = 'all'             # 记录所有语句（开发环境）
```

---

### 10.2 定期维护

```sql
-- VACUUM（回收空间）
VACUUM ANALYZE users;

-- 重建索引
REINDEX TABLE users;
```

**规则**：
- 定期 VACUUM（每天）
- 定期 ANALYZE（更新统计信息）
- 监控表膨胀

---

## 📚 参考资源

- [PostgreSQL 官方文档](https://www.postgresql.org/docs/)
- [Awesome PostgreSQL](https://github.com/dhamaniasad/awesome-postgres)
- [阿里云 PostgreSQL 最佳实践](https://github.com/digoal/blog)
- [Use The Index, Luke!](https://use-the-index-luke.com/)

---

**最后更新**: 2024-12-26
