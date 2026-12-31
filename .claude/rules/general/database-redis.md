---
paths:
  - "backend/**/redis/**/*"
  - "backend/**/*redis*.go"
  - "backend/migrations/**/*redis*.sql"
---

# Redis 设计与开发规范

> 参考来源：[Redis Best Practices](https://redis.io/docs/manual/), [阿里云 Redis 开发规范](https://github.com/alibaba/), [Redis 设计与实现](https://github.com/huangz1990/redis-3.0-annotated)

---

## 📋 目录

1. [Key 命名规范](#key-命名规范)
2. [数据类型选择](#数据类型选择)
3. [过期时间设计](#过期时间设计)
4. [集群与分片](#集群与分片)
5. [性能优化](#性能优化)
6. [并发控制](#并发控制)
7. [持久化策略](#持久化策略)
8. [安全规范](#安全规范)

---

## 1. Key 命名规范

### 1.1 命名格式

```
格式：业务名:模块名:功能:唯一标识
示例：
  assistant:session:12345                     # 会话数据
  assistant:user:profile:67890               # 用户资料
  assistant:cache:search:北京天气             # 搜索缓存
  assistant:lock:task:abc123                 # 分布式锁
  assistant:queue:tasks                      # 任务队列
```

**规则**：
- 使用冒号 `:` 分隔层级
- 全部小写，使用下划线分隔单词
- 有业务前缀，避免 key 冲突
- 见名知意，不使用缩写

---

### 1.2 长度限制

```bash
# ✅ 正确：简洁明了
assistant:session:12345

# ❌ 错误：过长
assistant:user:profile:detailed_information:including:all:fields:for:user:id:12345:with:metadata
```

**规则**：
- Key 长度 < 100 字符
- 值得平衡：可读性 vs 内存占用
- 超长 key 使用哈希值代替

---

### 1.3 命名示例

```bash
# 用户相关
assistant:user:{user_id}:profile         # 用户资料
assistant:user:{user_id}:sessions        # 用户会话列表（Set）
assistant:user:{user_id}:settings        # 用户设置（Hash）

# 会话相关
assistant:session:{session_id}           # 会话详情（Hash）
assistant:session:{session_id}:messages  # 会话消息列表（List）
assistant:session:{session_id}:lock      # 会话锁

# 缓存相关
assistant:cache:search:{query_hash}      # 搜索结果缓存
assistant:cache:llm:{prompt_hash}        # LLM 响应缓存

# 计数器
assistant:counter:daily:messages:{date}  # 每日消息数
assistant:counter:user:{user_id}:tokens # 用户 token 用量

# 队列
assistant:queue:tasks                    # 任务队列（List）
assistant:queue:dlq                      # 死信队列

# 锁
assistant:lock:user:{user_id}            # 用户锁
assistant:lock:task:{task_id}            # 任务锁
```

---

## 2. 数据类型选择

### 2.1 String（字符串）

**适用场景**：
- 简单的 KV 存储
- 计数器
- 分布式锁
- 缓存 JSON

```bash
# ✅ 正确使用
SET assistant:user:12345:name "Alice"
SET assistant:counter:visits 1000
INCR assistant:counter:visits

# 缓存 JSON
SET assistant:cache:user:12345 '{"id":12345,"name":"Alice"}' EX 3600

# ❌ 错误：用 String 存储复杂对象
SET assistant:user:12345 "id:12345,name:Alice,email:alice@example.com,age:25,..."
# 应该用 Hash
```

**规则**：
- 值 < 10KB 使用 String
- 超过 10KB 考虑压缩或拆分
- 计数器用 `INCR/DECR`
- 避免存储超大值（> 1MB）

---

### 2.2 Hash（哈希表）

**适用场景**：
- 对象存储（用户、会话）
- 配置项
- 多字段聚合

```bash
# ✅ 正确：存储用户对象
HMSET assistant:user:12345 \
    id 12345 \
    email "alice@example.com" \
    name "Alice" \
    created_at "2024-12-26"

# 获取部分字段
HMGET assistant:user:12345 email name

# 更新单个字段
HSET assistant:user:12345 name "Alice Updated"

# ❌ 错误：字段过多（> 100 个）
HMSET assistant:user:12345 field1 val1 field2 val2 ... field200 val200
```

**规则**：
- 小对象（< 100 字段）用 Hash
- 相比多个 String，节省内存
- 不要存储超大字段值（> 1MB）
- 字段数 < 100

---

### 2.3 List（列表）

**适用场景**：
- 消息队列
- 时间线
- 最新 N 条记录

```bash
# ✅ 正确：消息队列
LPUSH assistant:queue:tasks '{"type":"backtest","id":"123"}'
RPOP assistant:queue:tasks

# 最新 10 条消息
LPUSH assistant:session:12345:messages "消息1"
LRANGE assistant:session:12345:messages 0 9

# 限制列表长度
LPUSH assistant:session:12345:messages "新消息"
LTRIM assistant:session:12345:messages 0 99  # 只保留最新 100 条

# ❌ 错误：列表过大
LPUSH assistant:all:messages "消息"  # 无限增长，内存爆炸
```

**规则**：
- 列表长度 < 1000
- 使用 `LTRIM` 限制长度
- 大列表考虑分片
- 避免 `LRANGE 0 -1`（获取全部）

---

### 2.4 Set（集合）

**适用场景**：
- 去重
- 标签
- 共同好友
- 在线用户

```bash
# ✅ 正确：在线用户
SADD assistant:online:users user1 user2 user3
SISMEMBER assistant:online:users user1  # 检查是否在线
SCARD assistant:online:users  # 在线人数

# 标签
SADD assistant:article:12345:tags "AI" "技术" "教程"

# 共同好友
SINTER assistant:user:1:friends assistant:user:2:friends

# ❌ 错误：集合过大
SADD assistant:all:words word1 word2 ... word1000000  # 百万级集合
```

**规则**：
- 集合大小 < 10000
- 使用 `SCARD` 检查大小
- 大集合考虑 Sorted Set 或分片

---

### 2.5 Sorted Set（有序集合）

**适用场景**：
- 排行榜
- 延迟队列
- 优先级队列
- 时间范围查询

```bash
# ✅ 正确：排行榜
ZADD assistant:rank:users 1000 user1 950 user2 900 user3
ZREVRANGE assistant:rank:users 0 9 WITHSCORES  # Top 10

# 延迟队列（分数为时间戳）
ZADD assistant:delayed:tasks 1703577600 task1  # 2024-12-26 12:00:00
ZRANGEBYSCORE assistant:delayed:tasks 0 1703577600  # 获取到期任务

# 时间范围查询
ZADD assistant:events 1703577600 event1
ZRANGEBYSCORE assistant:events 1703577000 1703578000

# ❌ 错误：分数相同导致排序不稳定
ZADD assistant:rank:users 100 user1 100 user2  # 分数相同
```

**规则**：
- 有序集合大小 < 10000
- 分数使用整数（性能更好）
- 定期清理过期数据（`ZREMRANGEBYSCORE`）

---

### 2.6 类型选择总结

| 场景 | 推荐类型 | 示例 |
|------|---------|------|
| 简单 KV | String | 用户名、缓存 |
| 对象存储 | Hash | 用户对象、配置 |
| 队列 | List | 消息队列 |
| 去重/标签 | Set | 在线用户、标签 |
| 排行榜 | Sorted Set | 积分榜、延迟队列 |
| 计数器 | String + INCR | 访问量、点赞数 |
| 分布式锁 | String + SETNX | 锁 |

---

## 3. 过期时间设计

### 3.1 设置过期时间

```bash
# ✅ 正确：创建时设置过期
SET assistant:cache:search:query1 "result" EX 3600  # 1小时

# Hash 设置过期
HMSET assistant:user:12345 name "Alice"
EXPIRE assistant:user:12345 86400  # 1天

# ❌ 错误：不设置过期时间
SET assistant:cache:data "value"  # 永不过期，内存泄漏
```

**规则**：
- 缓存数据必须设置过期时间
- 使用 `EX`(秒) 或 `PX`(毫秒)
- 避免使用 `PERSIST` 取消过期

---

### 3.2 过期时间策略

```bash
# 短期缓存（秒级）
SET assistant:cache:api:result "data" EX 60  # 1分钟

# 中期缓存（小时级）
SET assistant:cache:search:query "data" EX 3600  # 1小时

# 长期缓存（天级）
SET assistant:session:12345 "data" EX 86400  # 1天

# 临时锁（秒级）
SET assistant:lock:task:123 "locked" EX 10  # 10秒
```

**推荐过期时间**：
- API 响应缓存：1-5 分钟
- 搜索结果：10-60 分钟
- 会话数据：1-7 天
- 分布式锁：10-30 秒
- 验证码：5-10 分钟

---

### 3.3 避免缓存雪崩

```bash
# ❌ 错误：所有 key 同时过期
SET assistant:cache:user:1 "data" EX 3600
SET assistant:cache:user:2 "data" EX 3600
SET assistant:cache:user:3 "data" EX 3600

# ✅ 正确：随机过期时间
SET assistant:cache:user:1 "data" EX 3540  # 3600 ± 60
SET assistant:cache:user:2 "data" EX 3610
SET assistant:cache:user:3 "data" EX 3580
```

**规则**：
- 过期时间加随机值（±10%）
- 避免大批量 key 同时过期
- 使用互斥锁防止缓存击穿

---

## 4. 集群与分片

### 4.1 Key 分片策略

```bash
# ✅ 正确：按用户 ID 分片
assistant:user:{user_id}:profile
# user_id % shard_count → 确定分片

# ✅ 正确：按日期分片
assistant:counter:daily:messages:{date}
# 2024-12-26, 2024-12-27, ...

# ❌ 错误：热点 key
assistant:global:counter  # 所有请求访问同一个 key
```

**规则**：
- 避免热点 key（访问集中）
- 按用户/日期/地区分片
- 使用 Hash Tag 控制分片：`{user:123}:profile`

---

### 4.2 Redis Cluster

```bash
# Hash Tag 确保相关 key 在同一节点
SET {user:123}:profile "data"
SET {user:123}:sessions "data"
# {user:123} 决定分片，两个 key 在同一节点

# 批量操作
MGET {user:123}:profile {user:123}:sessions
```

**规则**：
- 相关 key 使用相同 Hash Tag
- 批量操作（MGET/MSET）要在同一节点
- 避免跨节点操作

---

## 5. 性能优化

### 5.1 避免慢查询

```bash
# ✅ 正确：使用游标扫描
SCAN 0 MATCH assistant:session:* COUNT 100

# ❌ 错误：KEYS 阻塞
KEYS assistant:session:*  # 生产环境禁用

# ✅ 正确：分批删除
SCAN 0 MATCH assistant:temp:* COUNT 100
# 逐个 DEL

# ❌ 错误：FLUSHDB
FLUSHDB  # 清空数据库，阻塞所有操作
```

**禁用命令（生产环境）**：
- `KEYS *` - 使用 `SCAN` 代替
- `FLUSHDB/FLUSHALL` - 危险操作
- `SAVE` - 使用 `BGSAVE`
- `SHUTDOWN` - 危险操作

---

### 5.2 批量操作

```bash
# ✅ 正确：批量获取
MGET assistant:user:1:name assistant:user:2:name assistant:user:3:name

# ✅ 正确：Pipeline
MULTI
SET assistant:key1 value1
SET assistant:key2 value2
SET assistant:key3 value3
EXEC

# ❌ 错误：逐个操作
SET assistant:key1 value1
SET assistant:key2 value2
SET assistant:key3 value3
```

**规则**：
- 使用 `MGET/MSET` 批量操作
- 使用 Pipeline 减少网络开销
- Pipeline 一次 < 100 条命令

---

### 5.3 大 Key 拆分

```bash
# ❌ 错误：超大 String
SET assistant:all:data "10MB 数据"

# ✅ 正确：拆分为多个 key
SET assistant:data:part1 "1MB"
SET assistant:data:part2 "1MB"
...

# ❌ 错误：超大 Hash
HMSET assistant:user:12345 field1 val1 ... field10000 val10000

# ✅ 正确：拆分 Hash
HMSET assistant:user:12345:profile name "Alice" email "..."
HMSET assistant:user:12345:settings theme "dark" ...
```

**大 Key 标准**：
- String > 10KB
- List/Set/ZSet > 5000 个元素
- Hash > 100 个字段

**规则**：
- 拆分大 key
- 使用 `BIGKEYS` 命令检测
- 定期监控和清理

---

## 6. 并发控制

### 6.1 分布式锁

```bash
# ✅ 推荐：SET NX + EX（原子操作）
SET assistant:lock:task:123 "uuid_value" NX EX 10

# 释放锁（Lua 脚本保证原子性）
EVAL "if redis.call('get', KEYS[1]) == ARGV[1] then return redis.call('del', KEYS[1]) else return 0 end" \
    1 assistant:lock:task:123 "uuid_value"

# ❌ 错误：SETNX + EXPIRE（非原子）
SETNX assistant:lock:task:123 "value"
EXPIRE assistant:lock:task:123 10  # 中间可能宕机，锁永不过期
```

**规则**：
- 使用 `SET NX EX` 获取锁
- 锁值使用 UUID（防止误删）
- 使用 Lua 脚本释放锁
- 锁过期时间 > 业务执行时间

---

### 6.2 乐观锁（WATCH）

```bash
# ✅ 正确：使用 WATCH
WATCH assistant:counter:stock
val = GET assistant:counter:stock
if val > 0:
    MULTI
    DECR assistant:counter:stock
    EXEC
else:
    UNWATCH
```

**规则**：
- 读多写少场景使用乐观锁
- WATCH + MULTI + EXEC
- 失败时重试

---

### 6.3 计数器并发

```bash
# ✅ 正确：原子操作
INCR assistant:counter:visits
INCRBY assistant:counter:tokens 100
DECR assistant:counter:stock

# ❌ 错误：GET + SET
val = GET assistant:counter:visits
val = val + 1
SET assistant:counter:visits val  # 非原子，并发错误
```

---

## 7. 持久化策略

### 7.1 RDB vs AOF

| 持久化方式 | 优点 | 缺点 | 适用场景 |
|-----------|------|------|----------|
| **RDB** | 恢复快、文件小 | 数据丢失风险 | 缓存、可容忍丢失 |
| **AOF** | 数据安全 | 文件大、恢复慢 | 重要数据 |
| **RDB + AOF** | 兼顾性能和安全 | 占用资源多 | 生产环境推荐 |

**配置建议**：
```bash
# redis.conf

# RDB
save 900 1      # 15 分钟内至少 1 个 key 变化
save 300 10     # 5 分钟内至少 10 个 key 变化
save 60 10000   # 1 分钟内至少 10000 个 key 变化

# AOF
appendonly yes
appendfsync everysec  # 每秒同步（推荐）
```

---

## 8. 安全规范

### 8.1 访问控制

```bash
# 设置密码
requirepass your_secure_password

# 禁用危险命令
rename-command FLUSHDB ""
rename-command FLUSHALL ""
rename-command KEYS ""
rename-command CONFIG "CONFIG_ADMIN_ONLY"
```

---

### 8.2 网络安全

```bash
# 只监听内网
bind 127.0.0.1 10.0.0.1

# 不使用默认端口
port 6380  # 而不是 6379
```

---

## 9. 监控与运维

### 9.1 监控指标

```bash
# 查看信息
INFO stats
INFO memory
INFO replication

# 慢查询
SLOWLOG GET 10

# 大 key 检测
redis-cli --bigkeys

# 内存分析
redis-cli --memkeys
```

**关键指标**：
- 内存使用率（< 80%）
- 命中率（> 90%）
- 慢查询数量
- 过期 key 数量

---

### 9.2 内存管理

```bash
# 设置最大内存
maxmemory 2gb

# 淘汰策略
maxmemory-policy allkeys-lru  # LRU 淘汰

# 淘汰策略选择：
# - noeviction: 不淘汰（写入失败）
# - allkeys-lru: 所有 key LRU 淘汰（推荐）
# - volatile-lru: 只淘汰有过期时间的 key
# - allkeys-random: 随机淘汰
# - volatile-ttl: 淘汰 TTL 最小的 key
```

---

## 10. 最佳实践总结

### ✅ 推荐做法

1. **Key 命名规范化**（业务:模块:功能:ID）
2. **设置过期时间**（防止内存泄漏）
3. **避免大 Key**（< 10KB）
4. **使用批量操作**（MGET/Pipeline）
5. **使用分布式锁**（SET NX EX）
6. **避免热点 Key**（分片）
7. **监控和告警**（慢查询、内存）

### ❌ 禁止做法

1. **不设置过期时间**
2. **使用 KEYS 命令**（生产环境）
3. **存储超大值**（> 1MB）
4. **不使用连接池**
5. **不监控内存**
6. **使用弱密码**

---

## 📚 参考资源

- [Redis 官方文档](https://redis.io/docs/)
- [Redis 设计与实现](http://redisbook.com/)
- [阿里云 Redis 开发规范](https://developer.aliyun.com/article/)

---

**最后更新**: 2024-12-26
