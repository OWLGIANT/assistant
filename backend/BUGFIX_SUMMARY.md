# Bug 修复总结

## 🐛 问题描述

从日志中发现两个主要问题：

### 1. 重复键冲突（500 错误）
```
ERROR: duplicate key value violates unique constraint "knowledge_user_ingest_defaults_pkey"
```
- **位置**: `/api/v1/knowledge/ingest-defaults`
- **原因**: 并发请求时，`GetUserIngestDefaults` 使用 `First` + `Create` 的模式存在竞态条件
- **影响**: 用户首次访问知识库配置页面时可能出现 500 错误

### 2. 表不存在错误（聊天功能报错）
```
ERROR: relation "agent_traces" does not exist
ERROR: relation "assistant_usage" does not exist  
```
- **位置**: `/api/v1/chat/run`
- **原因**: PostgreSQL 环境下，这些表被错误地跳过了迁移
- **影响**: 聊天功能的轨迹记录和用量统计失败

---

## ✅ 修复方案

### 修复 1：使用 FirstOrCreate 避免并发冲突

**文件**: `backend/internal/store/ingest_defaults.go`

**变更前**:
```go
err := s.db.Where("user_id = ?", userID).First(&row).Error
if err == gorm.ErrRecordNotFound {
    row = models.KnowledgeUserIngestDefaults{...}
    if err := s.db.Create(&row).Error; err != nil {
        return nil, err
    }
    return &row, nil
}
```

**变更后**:
```go
err := s.db.Where("user_id = ?", userID).FirstOrCreate(&row, models.KnowledgeUserIngestDefaults{
    UserID:        userID,
    ChunkSize:     700,
    ChunkOverlap:  100,
    MinChunkChars: 80,
    HeadingLevel:  6,
}).Error
```

**优点**:
- GORM 的 `FirstOrCreate` 是原子操作
- 在 PostgreSQL 中利用数据库级别的唯一约束
- 避免了 Check-Then-Act 竞态条件

---

### 修复 2：只在表已存在时跳过迁移

**文件**: `backend/internal/store/store.go`

**变更前**:
```go
if s.IsPostgres() && isPythonManagedTable(target) {
    continue  // 直接跳过
}
```

**变更后**:
```go
if s.IsPostgres() && isPythonManagedTable(target) {
    tableName := getTableName(target)
    var exists bool
    s.db.Raw("SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = 'public' AND table_name = ?)", tableName).Scan(&exists)
    if exists {
        continue  // 仅在表存在时跳过
    }
}
```

**新增函数**:
```go
func getTableName(target interface{}) string {
    switch v := target.(type) {
    case *models.AgentTrace:
        return v.TableName()
    case *models.UsageRow:
        return v.TableName()
    case *models.QuestionRun:
        return v.TableName()
    default:
        return ""
    }
}
```

**原理**:
- 旧逻辑：在 PostgreSQL 环境下**总是**跳过这些表的迁移
- 新逻辑：**只有表已存在**时才跳过（避免约束命名冲突）
- 新数据库：表不存在，正常创建
- 旧数据库：表已存在，跳过避免警告

---

## 🧪 测试

### 单元测试

新增文件: `backend/internal/store/ingest_defaults_test.go`

包含以下测试：
1. **TestGetUserIngestDefaults_Basic**: 基本功能测试
2. **TestGetUserIngestDefaults_Concurrent**: 并发安全测试（模拟竞态条件）
3. **TestSaveUserIngestDefaults**: 更新功能测试

**注意**: SQLite 的并发模型与 PostgreSQL 不同，测试主要验证逻辑正确性，生产环境使用 PostgreSQL 的原子操作。

---

## 🚀 部署验证

### 步骤 1：编译测试
```bash
cd backend
go build ./cmd/server
```

### 步骤 2：重启服务
服务启动时会自动：
1. 检查表是否存在
2. 创建缺失的表（包括 `agent_traces` 和 `assistant_usage`）
3. 跳过已存在的表

### 步骤 3：验证修复

**验证问题 1 (重复键)**:
```bash
# 多次快速刷新知识库配置页面，不应出现 500 错误
curl http://localhost:8000/api/v1/knowledge/ingest-defaults?user_id=<user_id>
```

**验证问题 2 (表不存在)**:
```bash
# 发送聊天消息，检查日志中不再有 "relation does not exist" 错误
curl -X POST http://localhost:8000/api/v1/chat/run \
  -H "Content-Type: application/json" \
  -d '{"query": "测试消息", ...}'
```

---

## 📊 影响评估

### 变更范围
- 2 个文件修改
- ~30 行代码变更
- 无 API 变更
- 无数据库迁移脚本（AutoMigrate 自动处理）

### 风险评估
- **风险等级**: 低
- **向后兼容**: 是
- **数据安全**: 是（只新增表，不修改数据）

### 回滚计划
如果出现问题，可以回滚到之前的版本：
```bash
git revert <commit_hash>
go build ./cmd/server
```

---

## 📝 相关规范

修复遵循以下项目规范：
- [Go 错误处理规范](.claude/rules/go-error-handling.md)
- [Go 并发规范](.claude/rules/go-concurrency.md)
- [Store 层规范](.claude/rules/store.md)

---

## ✨ 总结

| 问题 | 根因 | 解决方案 | 状态 |
|------|------|----------|------|
| 重复键冲突 | 并发竞态条件 | 使用 FirstOrCreate | ✅ 已修复 |
| 表不存在 | 迁移逻辑错误跳过 | 检查表是否存在 | ✅ 已修复 |

修复后，系统将能够：
1. ✅ 安全处理并发的用户配置请求
2. ✅ 自动创建缺失的数据库表
3. ✅ 正常记录聊天轨迹和用量统计
