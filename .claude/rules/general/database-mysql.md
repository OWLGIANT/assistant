---
paths:
  - "backend/**/mysql/**/*"
  - "backend/**/*mysql*.go"
  - "backend/migrations/**/*mysql*.sql"
---

# MySQL 数据库设计与开发规范

> 参考来源：[MySQL Best Practices](https://github.com/mysql), [Alibaba MySQL规范](https://github.com/alibaba/p3c), [Google MySQL Style Guide](https://google.github.io/styleguide/)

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

### 1.1 表名与字段名

```sql
-- ✅ 正确：小写 + 下划线
CREATE TABLE user_profiles (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

-- ❌ 错误：驼峰、大写
CREATE TABLE UserProfiles (
    userId BIGINT
);
```

**规则**：
- 全部小写，使用下划线
- 表名使用复数（`users`, `orders`）
- MySQL 在 Linux 下大小写敏感，建议统一小写

---

## 2. 表设计规范

### 2.1 存储引擎选择

```sql
-- ✅ 正确：使用 InnoDB（默认）
CREATE TABLE users (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    email VARCHAR(255) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- ❌ 错误：使用 MyISAM（不支持事务）
CREATE TABLE logs (
    id INT PRIMARY KEY
) ENGINE=MyISAM;
```

**规则**：
- 必须使用 `InnoDB`（支持事务、外键、行锁）
- 字符集使用 `utf8mb4`（支持 emoji）
- 排序规则使用 `utf8mb4_unicode_ci`

---

### 2.2 主键设计

```sql
-- ✅ 推荐：BIGINT UNSIGNED AUTO_INCREMENT
CREATE TABLE users (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    email VARCHAR(255) NOT NULL
);

-- ✅ 可选：UUID（需要二进制存储）
CREATE TABLE users (
    id BINARY(16) PRIMARY KEY DEFAULT (UUID_TO_BIN(UUID())),
    email VARCHAR(255) NOT NULL
);

-- ❌ 错误：VARCHAR 做主键
CREATE TABLE users (
    email VARCHAR(255) PRIMARY KEY  -- ❌ 业务字段不做主键
);
```

**规则**：
- 优先使用 `BIGINT UNSIGNED AUTO_INCREMENT`
- UUID 需要用 `BINARY(16)` 存储（不要用 `VARCHAR(36)`）
- 不使用业务字段做主键
- 主键字段统一命名为 `id`

---

### 2.3 时间戳字段

```sql
-- ✅ 正确：DATETIME + DEFAULT
CREATE TABLE users (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted_at DATETIME DEFAULT NULL
);
```

**规则**：
- 使用 `DATETIME` 而不是 `TIMESTAMP`（范围更大）
- `created_at` 默认 `CURRENT_TIMESTAMP`
- `updated_at` 使用 `ON UPDATE CURRENT_TIMESTAMP`
- 软删除使用 `deleted_at`

---

### 2.4 表必备字段

```sql
CREATE TABLE example (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    -- ... 业务字段 ...
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    deleted_at DATETIME DEFAULT NULL,
    INDEX idx_deleted_at (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

**规则**：
- 必备字段：`id`, `created_at`, `updated_at`
- 软删除：`deleted_at`
- 大表必须分区

---

## 3. 字段设计规范

### 3.1 字段类型选择

| 场景 | 推荐类型 | 示例 |
|------|---------|------|
| 主键 | `BIGINT UNSIGNED` | `id BIGINT UNSIGNED` |
| 金额 | `DECIMAL(10,2)` | `amount DECIMAL(10,2)` |
| 短字符串 | `VARCHAR(100)` | `name VARCHAR(100)` |
| 长文本 | `TEXT` | `content TEXT` |
| 布尔值 | `TINYINT(1)` | `is_active TINYINT(1)` |
| 日期时间 | `DATETIME` | `created_at DATETIME` |
| JSON | `JSON` (5.7+) | `metadata JSON` |

```sql
-- ✅ 正确
CREATE TABLE products (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    name VARCHAR(100) NOT NULL,
    price DECIMAL(10,2) NOT NULL,
    is_active TINYINT(1) DEFAULT 1,
    metadata JSON
);

-- ❌ 错误
CREATE TABLE products (
    id INT,                    -- ❌ 应该用 BIGINT UNSIGNED
    price FLOAT,               -- ❌ 金额应该用 DECIMAL
    is_active CHAR(1)          -- ❌ 布尔值应该用 TINYINT(1)
);
```

**规则**：
- 整数：`TINYINT`(1字节), `INT`(4字节), `BIGINT`(8字节)
- 金额必须用 `DECIMAL`，不用 `FLOAT/DOUBLE`
- 布尔值用 `TINYINT(1)`，不用 `BOOLEAN`（MySQL 中是别名）
- 字符串：短用 `VARCHAR`，长用 `TEXT`

---

### 3.2 字段长度

```sql
-- ✅ 正确：合理的长度
email VARCHAR(255)        -- 邮箱
username VARCHAR(50)      -- 用户名
phone VARCHAR(20)         -- 手机号
content TEXT              -- 长文本

-- ❌ 错误：过长或过短
email VARCHAR(1000)       -- 过长
username VARCHAR(10)      -- 过短
```

**规则**：
- VARCHAR 长度根据实际需求设置
- 不要预留过大长度（影响性能）
- 超过 255 字符考虑 `TEXT`

---

### 3.3 NOT NULL vs NULL

```sql
-- ✅ 正确：核心字段 NOT NULL
CREATE TABLE users (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    email VARCHAR(255) NOT NULL,
    username VARCHAR(50) NOT NULL,
    nickname VARCHAR(50),  -- 可选字段可以 NULL
    deleted_at DATETIME DEFAULT NULL
);
```

**规则**：
- 核心业务字段使用 `NOT NULL`
- 可选字段可以 `NULL`
- NULL 字段不参与索引（特殊处理）

---

## 4. 索引设计规范

### 4.1 索引创建原则

```sql
-- ✅ 正确：为查询字段创建索引
ALTER TABLE users ADD INDEX idx_email (email);
ALTER TABLE users ADD INDEX idx_created_at (created_at);
ALTER TABLE sessions ADD INDEX idx_user_created (user_id, created_at);

-- ❌ 错误：过度索引
ALTER TABLE users ADD INDEX idx_id (id);  -- 主键自动有索引
ALTER TABLE users ADD INDEX idx_name (name);  -- 低区分度，不需要
```

**规则**：
- WHERE / JOIN / ORDER BY 的字段需要索引
- 单表索引数 ≤ 5 个
- 低区分度字段（如性别）不建索引
- 不为主键重复建索引

---

### 4.2 复合索引设计

```sql
-- ✅ 正确：等值在前，范围在后
ALTER TABLE orders ADD INDEX idx_user_status_created (
    user_id,     -- 等值查询
    status,      -- 等值查询
    created_at   -- 范围查询
);

-- 适用查询：
-- SELECT * FROM orders WHERE user_id = 1 AND status = 'paid' AND created_at > '2024-01-01';

-- ❌ 错误：范围查询在前
ALTER TABLE orders ADD INDEX idx_created_user (created_at, user_id);
```

**规则**：
- 顺序：等值 > 范围 > 排序
- 区分度高的在前
- 遵循「最左前缀原则」
- 复合索引字段数 ≤ 5

---

### 4.3 索引长度

```sql
-- ✅ 正确：为长字符串创建前缀索引
ALTER TABLE articles ADD INDEX idx_title (title(50));  -- 只索引前 50 字符
ALTER TABLE articles ADD INDEX idx_url (url(100));

-- 查询前缀索引区分度
SELECT 
    COUNT(DISTINCT LEFT(title, 10)) / COUNT(*) AS selectivity_10,
    COUNT(DISTINCT LEFT(title, 20)) / COUNT(*) AS selectivity_20,
    COUNT(DISTINCT LEFT(title, 50)) / COUNT(*) AS selectivity_50
FROM articles;
```

**规则**：
- VARCHAR 超过 50 字符考虑前缀索引
- 前缀长度选择：区分度 > 85%
- TEXT/BLOB 必须使用前缀索引

---

### 4.4 覆盖索引

```sql
-- ✅ 推荐：覆盖索引（索引包含所有查询字段）
ALTER TABLE users ADD INDEX idx_email_name (email, name);

-- 查询不需要回表
SELECT email, name FROM users WHERE email = 'test@example.com';

-- EXPLAIN 显示 Using index
```

**规则**：
- 高频查询使用覆盖索引
- 减少回表次数
- 适用于查询字段少的场景

---

## 5. SQL 编写规范

### 5.1 SELECT 查询

```sql
-- ✅ 正确：明确字段
SELECT id, email, name FROM users WHERE status = 1;

-- ❌ 错误
SELECT * FROM users;  -- 避免 SELECT *
SELECT id, email, (SELECT COUNT(*) FROM orders WHERE user_id = users.id) AS order_count FROM users;  -- 避免子查询
```

**规则**：
- 禁止 `SELECT *`
- 避免在 SELECT 中使用子查询
- 大表查询必须加 `LIMIT`

---

### 5.2 分页查询

```sql
-- ✅ 推荐：延迟关联（适合大 OFFSET）
SELECT u.id, u.email 
FROM users u
INNER JOIN (
    SELECT id FROM users WHERE status = 1 ORDER BY id LIMIT 1000, 20
) tmp ON u.id = tmp.id;

-- ✅ 可选：标签记录法
SELECT id, email FROM users WHERE id > 10000 ORDER BY id LIMIT 20;

-- ❌ 错误：大 OFFSET
SELECT * FROM users ORDER BY id LIMIT 1000000, 20;  -- 性能极差
```

**规则**：
- OFFSET < 1000 可直接使用
- OFFSET > 1000 使用延迟关联或标签记录法
- 禁止 OFFSET > 100000

---

### 5.3 COUNT 查询

```sql
-- ✅ 推荐：COUNT(*) 或 COUNT(1)
SELECT COUNT(*) FROM users;
SELECT COUNT(1) FROM users;

-- ✅ 有条件时使用索引字段
SELECT COUNT(id) FROM users WHERE status = 1;

-- ❌ 避免：COUNT(主键)
SELECT COUNT(id) FROM users;  -- 比 COUNT(*) 慢
```

**规则**：
- InnoDB 下 `COUNT(*)` 和 `COUNT(1)` 性能一致
- 大表避免无条件 COUNT（使用估算或缓存）
- 分表后使用汇总表

---

### 5.4 JOIN 优化

```sql
-- ✅ 正确：小表驱动大表
SELECT u.id, u.email, o.amount
FROM users u
INNER JOIN orders o ON u.id = o.user_id
WHERE u.status = 1;

-- ❌ 错误：大表驱动小表
SELECT o.id, o.amount, u.email
FROM orders o
INNER JOIN users u ON o.user_id = u.id
WHERE u.status = 1;
```

**规则**：
- 小表驱动大表
- JOIN 字段必须有索引
- 超过 3 个表 JOIN 需要优化

---

## 6. 事务处理规范

### 6.1 事务使用

```sql
-- ✅ 正确：事务范围小
START TRANSACTION;
UPDATE accounts SET balance = balance - 100 WHERE id = 1;
UPDATE accounts SET balance = balance + 100 WHERE id = 2;
COMMIT;

-- ❌ 错误：事务包含查询大表
START TRANSACTION;
SELECT * FROM large_table;  -- ❌ 大量数据读取
UPDATE accounts SET balance = balance - 100 WHERE id = 1;
COMMIT;
```

**规则**：
- 事务时间 < 1 秒
- 不在事务中查询大表
- 不在事务中调用外部服务
- 避免长事务

---

### 6.2 隔离级别

```sql
-- MySQL 默认：REPEATABLE READ（可重复读）

-- 修改隔离级别
SET SESSION TRANSACTION ISOLATION LEVEL READ COMMITTED;

-- 查看隔离级别
SELECT @@transaction_isolation;
```

**规则**：
- 默认 `REPEATABLE READ`
- 读多写少场景可用 `READ COMMITTED`
- 避免 `SERIALIZABLE`

---

## 7. 锁使用规范

### 7.1 行锁

```sql
-- ✅ 正确：显式加锁
START TRANSACTION;
SELECT * FROM accounts WHERE id = 1 FOR UPDATE;
UPDATE accounts SET balance = balance - 100 WHERE id = 1;
COMMIT;

-- 共享锁（读锁）
SELECT * FROM accounts WHERE id = 1 LOCK IN SHARE MODE;
```

**规则**：
- 使用 `FOR UPDATE` 加排他锁
- 使用 `LOCK IN SHARE MODE` 加共享锁
- 锁定最少的行
- 锁定时间最短

---

### 7.2 避免死锁

```sql
-- ✅ 正确：统一加锁顺序
START TRANSACTION;
SELECT * FROM accounts WHERE id IN (1, 2) ORDER BY id FOR UPDATE;
COMMIT;

-- 设置死锁超时
SET innodb_lock_wait_timeout = 5;
```

**规则**：
- 统一加锁顺序（按主键排序）
- 一次性加锁
- 设置锁超时
- 捕获死锁异常并重试

---

## 8. 性能优化规范

### 8.1 慢查询优化

```sql
-- 1. 开启慢查询日志
SET GLOBAL slow_query_log = 1;
SET GLOBAL long_query_time = 0.1;  -- 100ms

-- 2. 使用 EXPLAIN 分析
EXPLAIN SELECT * FROM users WHERE email = 'test@example.com';

-- 3. 查看执行计划关键字段
-- type: ALL（全表扫描）❌ → ref/eq_ref（索引查找）✅
-- rows: 扫描行数（越少越好）
-- Extra: Using filesort（文件排序）❌
```

**规则**：
- 查询 > 100ms 需要优化
- 避免全表扫描（type = ALL）
- 避免文件排序（Using filesort）
- 创建合适索引

---

### 8.2 批量操作

```sql
-- ✅ 推荐：批量插入
INSERT INTO users (email, name) VALUES
    ('user1@example.com', 'User 1'),
    ('user2@example.com', 'User 2'),
    ('user3@example.com', 'User 3');

-- 或使用 LOAD DATA（最快）
LOAD DATA INFILE '/path/to/data.csv'
INTO TABLE users
FIELDS TERMINATED BY ','
LINES TERMINATED BY '\n';

-- ❌ 错误：逐条插入
INSERT INTO users (email, name) VALUES ('user1@example.com', 'User 1');
INSERT INTO users (email, name) VALUES ('user2@example.com', 'User 2');
```

**规则**：
- 批量插入，每次 500-1000 条
- 大批量使用 `LOAD DATA`
- 批量更新使用 `CASE WHEN`

---

### 8.3 表分区

```sql
-- 按时间分区
CREATE TABLE logs (
    id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
    user_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME NOT NULL
)
PARTITION BY RANGE (YEAR(created_at)) (
    PARTITION p2023 VALUES LESS THAN (2024),
    PARTITION p2024 VALUES LESS THAN (2025),
    PARTITION p2025 VALUES LESS THAN (2026)
);
```

**规则**：
- 单表超过 500 万行考虑分区
- 按时间分区（方便归档）
- 分区字段必须在主键中

---

### 8.4 读写分离

```
应用层：
  ├─ 写操作 → 主库（Master）
  └─ 读操作 → 从库（Slave）

主从复制：
  Master → Binlog → Slave
```

**规则**：
- 读多写少场景使用读写分离
- 注意主从延迟（延迟敏感查询走主库）
- 使用连接池区分主从

---

### 8.5 避免冗余查询

```go
// ❌ 错误：先检查存在，再查询数据（两次查询）
exists := HasUserMessages(sessionID)      // 查询 1：SELECT COUNT(*) > 0
messages := ListMessages(sessionID, 50)   // 查询 2：SELECT * FROM messages

// ✅ 正确：先查询数据，再判断存在（一次查询）
messages := ListMessages(sessionID, 50)   // 查询 1：SELECT * FROM messages
exists := len(messages) > 0               // 内存判断：无额外查询
```

**反模式识别**：

```go
// 🚫 反模式 1：Has + Get
if HasRecord(id) {           // SELECT COUNT(*) FROM table WHERE id = ?
    record := GetRecord(id)  // SELECT * FROM table WHERE id = ?
}

// ✅ 正确：直接 Get，判断 nil
record := GetRecord(id)      // SELECT * FROM table WHERE id = ?
if record != nil {
    // 使用 record
}

// 🚫 反模式 2：Count + List
count := CountMessages(sessionID)         // SELECT COUNT(*) FROM messages
if count > 0 {
    messages := ListMessages(sessionID)   // SELECT * FROM messages
}

// ✅ 正确：直接 List，判断长度
messages := ListMessages(sessionID)       // SELECT * FROM messages
if len(messages) > 0 {
    // 使用 messages
}

// 🚫 反模式 3：Exists + List（最常见）
isFirst := !HasUserMessages(sessionID)    // SELECT EXISTS(SELECT 1 FROM messages WHERE role='user')
messages := ListMessages(sessionID, 50)   // SELECT * FROM messages LIMIT 50

// ✅ 正确：复用查询结果
messages := ListMessages(sessionID, 50)   // SELECT * FROM messages LIMIT 50
isFirst := len(messages) == 0             // 内存判断
```

**性能对比**：

| 场景 | 反模式 | 优化后 | 提升 |
|------|--------|--------|------|
| 检查 + 查询 | 2 次查询 | 1 次查询 | **50%** |
| 计数 + 列表 | 2 次查询 | 1 次查询 | **50%** |
| 存在 + 获取 | 2 次查询 | 1 次查询 | **50%** |
| 延迟 | ~10-20ms | ~5-10ms | **50%** |

**规则**：
- 先查询数据，再在内存中判断
- 避免"先检查存在性，再查询数据"
- `Has/Count/Exists` 通常可以用 `Get/List` 的结果判断
- 两次查询的返回值若有包含关系，优先用信息量大的那次

**适用场景**：
1. ✅ 判断是否首条消息：`len(messages) == 0` 代替 `!HasMessages()`
2. ✅ 判断记录存在：`record != nil` 代替 `Exists(id)`
3. ✅ 判断非空列表：`len(list) > 0` 代替 `Count() > 0`
4. ✅ 判断用户权限：`FindUser(id) != nil` 代替 `HasUser(id)`

**例外场景**：
- ❌ 只需要存在性判断，不需要数据内容（如权限校验后不使用数据）
- ❌ 数据量极大，Get/List 返回的数据远超需要（如 `COUNT(*)` vs `SELECT *`）
- ❌ 存在性检查使用覆盖索引，Get/List 需要回表（性能差异明显）

**排查方法**：

```bash
# 搜索代码中的反模式
grep -n "Has.*(" *.go | grep -A 3 "List\|Get"
grep -n "Count.*(" *.go | grep -A 3 "List\|Get"
grep -n "Exists.*(" *.go | grep -A 3 "List\|Get"
```

**重构建议**：
1. 先 List/Get 再判断：数据结果包含存在性信息
2. 判断逻辑就近：存在性判断紧跟数据查询
3. 命名清晰：`isFirstMessage := len(messages) == 0`

---

## 9. 安全规范

### 9.1 防止 SQL 注入

```go
// ✅ 正确：使用预处理语句
stmt, _ := db.Prepare("SELECT * FROM users WHERE email = ?")
stmt.Query(email)

// ❌ 错误：拼接 SQL
query := "SELECT * FROM users WHERE email = '" + email + "'"
db.Query(query)
```

---

### 9.2 权限控制

```sql
-- 创建应用用户
CREATE USER 'app_user'@'%' IDENTIFIED BY 'secure_password';
GRANT SELECT, INSERT, UPDATE, DELETE ON assistant.* TO 'app_user'@'%';

-- 只读用户
CREATE USER 'readonly'@'%' IDENTIFIED BY 'secure_password';
GRANT SELECT ON assistant.* TO 'readonly'@'%';
```

---

## 10. 监控与维护

### 10.1 慢查询监控

```sql
-- 查看慢查询
SELECT * FROM mysql.slow_log ORDER BY query_time DESC LIMIT 10;
```

---

### 10.2 表优化

```sql
-- 分析表
ANALYZE TABLE users;

-- 优化表
OPTIMIZE TABLE users;
```

---

## 📚 参考资源

- [MySQL 官方文档](https://dev.mysql.com/doc/)
- [阿里巴巴 Java 开发手册 - MySQL 规约](https://github.com/alibaba/p3c)
- [High Performance MySQL](https://www.oreilly.com/library/view/high-performance-mysql/9781492080503/)

---

**最后更新**: 2024-12-26
