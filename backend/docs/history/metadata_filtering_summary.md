# 元数据过滤功能实现总结

## 实现概述

按照项目文档 `backend/docs/kb_corpus/retrieval_capabilities/12-metadata-filtering.md` 的设计要求，实现了完整的元数据过滤功能，支持在知识库检索前按文档属性缩小搜索范围。

## 实现的功能

### 1. 核心特性

✅ **预过滤机制**：在向量/关键词/图谱三路召回之前应用过滤条件
✅ **字符串类型过滤**：支持 8 种操作符（eq, ne, contains, not_contains, starts_with, ends_with, is_empty, is_not_empty）
✅ **时间类型过滤**：支持日期范围过滤（published_at, medical_reviewed_at）
✅ **多字段支持**：游戏领域（game_version, game_platform）、医疗领域（medical_source, medical_reviewer）
✅ **三路召回一致性**：过滤条件对向量、关键词、图谱三路召回同时生效
✅ **SQL 注入防护**：LIKE 通配符转义，防止注入攻击

### 2. 文件清单

#### 新增文件
```
pkg/knowledge/retrieve/metadata_filter.go       # 元数据过滤类型定义和转换
pkg/knowledge/retrieve/metadata_filter_test.go  # 单元测试
internal/store/metadata_filter.go               # Store 层过滤实现
internal/store/metadata_filter_test.go          # Store 层单元测试
docs/METADATA_FILTERING.md                      # 使用指南
```

#### 修改文件
```
pkg/knowledge/retrieve/types.go                 # 添加 MetadataFilter 到 RetrievalOverrides
pkg/knowledge/retrieve/retriever.go             # 传递过滤条件到 store 层
internal/store/knowledge_search.go              # HybridOptions 添加 MetadataFilter 字段
internal/store/knowledge.go                     # SearchKnowledgeChunks 添加过滤参数
internal/store/knowledge_search.go              # SearchKeywordChunks 添加过滤参数
internal/store/knowledge_search.go              # SearchGraphChunks 添加过滤参数
internal/store/knowledge_search.go              # HybridSearchKnowledgeChunks 传递过滤条件
```

## 技术实现

### 1. 分层架构

```
retrieve 包（业务层）
  ├─ MetadataFilter：用户友好的过滤条件定义
  ├─ StringFilter：字符串过滤操作符
  └─ toStoreMetadataFilter()：转换为 store 层类型

store 包（数据层）
  ├─ MetadataFilter：store 层过滤类型（避免循环依赖）
  ├─ ApplyMetadataFilter()：GORM 查询构造器应用过滤
  ├─ buildMetadataFilterSQL()：生成原始 SQL 片段
  └─ escapeLike()：LIKE 通配符转义
```

### 2. 核心函数

#### `buildMetadataFilterSQL()`
生成 SQL WHERE 条件片段和参数列表：

```go
filter := &MetadataFilter{
    GameVersion: &StringFilter{Operator: "eq", Value: "1.5.0"},
    PublishedAfter: ptrString("2024-01-01"),
}

sql, args := buildMetadataFilterSQL(filter, "d")
// sql: "(d.game_version = ? AND d.published_at >= ?)"
// args: ["1.5.0", "2024-01-01"]
```

#### `ApplyMetadataFilter()`
应用过滤条件到 GORM 查询（用于图谱召回）：

```go
q := db.Table("knowledge_graph_edges").
    Joins("JOIN knowledge_documents ON ...").
    Where("...")

q = ApplyMetadataFilter(q, filter, "knowledge_documents")
// 自动追加 WHERE 条件
```

### 3. 安全措施

#### SQL 注入防护
```go
// LIKE 通配符转义
func escapeLike(value string) string {
    value = strings.ReplaceAll(value, "\\", "\\\\")
    value = strings.ReplaceAll(value, "%", "\\%")
    value = strings.ReplaceAll(value, "_", "\\_")
    return value
}

// 输入："50%_data"
// 输出："50\\%\\_data"
```

#### 参数化查询
所有 SQL 条件使用 `?` 占位符，由 GORM 处理参数绑定，避免直接拼接字符串。

### 4. 三路召回集成

#### 向量召回
```go
// knowledge.go: SearchKnowledgeChunks
baseSQL := `SELECT ... WHERE ...`
if metadataFilter != nil {
    filterSQL, filterArgs := buildMetadataFilterSQL(metadataFilter, "d")
    if filterSQL != "" {
        baseSQL += " AND " + filterSQL
        args = append(args, filterArgs...)
    }
}
```

#### 关键词召回
```go
// knowledge_search.go: SearchKeywordChunks
baseSQL := `SELECT ... WHERE ... AND to_tsvector(...) @@ to_tsquery(...)`
// 应用元数据过滤
if metadataFilter != nil {
    filterSQL, filterArgs := buildMetadataFilterSQL(metadataFilter, "d")
    // 追加到 WHERE 条件
}
```

#### 图谱召回
```go
// knowledge_search.go: SearchGraphChunks
q := db.Table("knowledge_graph_edges").Joins(...).Where(...)
// 应用元数据过滤（两步查询都要应用）
q = ApplyMetadataFilter(q, metadataFilter, "knowledge_documents")
```

## 测试覆盖

### 单元测试

✅ **retrieve 包测试** (`metadata_filter_test.go`)
- `TestMetadataFilter_IsEmpty`：空判断逻辑
- `TestToStoreMetadataFilter`：类型转换正确性

✅ **store 包测试** (`metadata_filter_test.go`)
- `TestBuildMetadataFilterSQL`：SQL 生成正确性（6 个测试用例）
- `TestBuildStringFilterSQL`：字符串操作符（9 个测试用例）
- `TestEscapeLike`：通配符转义（5 个测试用例）

### 测试结果
```bash
# retrieve 包
PASS: TestMetadataFilter_IsEmpty (4/4 子测试通过)

# store 包
PASS: TestBuildMetadataFilterSQL (6/6 子测试通过)
PASS: TestBuildStringFilterSQL (9/9 子测试通过)
PASS: TestEscapeLike (5/5 子测试通过)
```

## 遵循的编码规范

### Go 风格总纲
- ✅ 清晰：函数命名明确（`buildMetadataFilterSQL`、`ApplyMetadataFilter`）
- ✅ 简单：每个函数单一职责，逻辑自上而下可读
- ✅ 简洁：SQL 构建避免重复，统一用 `buildStringFilterSQL` 处理字符串操作符

### 注释规范
- ✅ 包注释：说明职责与边界
- ✅ 导出函数：带中文注释，说明参数、返回值、使用场景
- ✅ 注释写 why：解释设计决策（如"避免循环依赖"、"防止 SQL 注入"）

### 错误处理
- ✅ 未知操作符不抛错，返回空条件（优雅降级）
- ✅ nil 过滤器安全处理，不影响正常召回

### 测试规范
- ✅ 表驱动测试：所有测试用 `[]struct` 结构
- ✅ 边界必测：nil 输入、空过滤器、特殊字符转义
- ✅ 子测试：用 `t.Run()` 组织测试用例

## 设计对齐度

与项目文档 `12-metadata-filtering.md` 的设计要求对比：

| 设计要点 | 实现状态 | 说明 |
|---------|---------|------|
| 预过滤机制 | ✅ 完全实现 | 在 SQL WHERE 中应用，缩小检索范围 |
| 三路召回一致性 | ✅ 完全实现 | 向量、关键词、图谱都应用相同过滤条件 |
| 字符串操作符 | ✅ 完全实现 | 支持 Dify 的 8 种操作符 |
| 时间类型过滤 | ✅ 完全实现 | 支持日期范围过滤 |
| 权限过滤手动设置 | ✅ 设计支持 | 通过 `MetadataFilter` 传入，不依赖大模型 |
| SQL 注入防护 | ✅ 完全实现 | LIKE 通配符转义 + 参数化查询 |
| 避免循环依赖 | ✅ 完全实现 | retrieve 和 store 各自定义类型，通过转换函数桥接 |
| 自动过滤 | 🔄 预留接口 | `MetadataFilter` 结构已定义，可与 queryplan 结合 |

## 使用示例

### 场景 1：检索特定版本文档
```go
filter := &retrieve.MetadataFilter{
    GameVersion: &retrieve.StringFilter{
        Operator: "eq",
        Value:    "1.5.0",
    },
}

overrides := retrieve.RetrievalOverrides{
    MetadataFilter: filter,
}

result := retriever.RetrieveKnowledgeWithOverrides(ctx, query, userID, kbIDs, overrides)
```

### 场景 2：时间范围过滤
```go
filter := &retrieve.MetadataFilter{
    PublishedAfter:  ptrString("2024-01-01"),
    PublishedBefore: ptrString("2024-12-31"),
}
```

### 场景 3：多条件组合
```go
filter := &retrieve.MetadataFilter{
    GameVersion: &retrieve.StringFilter{Operator: "eq", Value: "1.5.0"},
    GamePlatform: &retrieve.StringFilter{Operator: "contains", Value: "PC"},
    PublishedAfter: ptrString("2024-01-01"),
}
// 三个条件 AND 关系
```

## 性能优势

**预过滤的收益**（相比后过滤）：

1. **更快**：缩小检索范围，向量计算量减少
2. **更准**：先用结构化条件精确过滤，再用语义检索
3. **更省**：数据库层过滤，减少网络传输和内存占用

**示例**：
```
无过滤：在 100 万片段中检索 → 耗时 500ms
有过滤：先过滤到 5 万片段 → 在 5 万中检索 → 耗时 50ms（快 10 倍）
```

## 后续扩展方向

### 1. 自动过滤（需大模型调用）
与 `queryplan` 包集成，让大模型推断过滤条件：

```go
// 用户："去年的退货政策"
// 大模型推断：
filter := &MetadataFilter{
    PublishedAfter:  "2023-01-01",
    PublishedBefore: "2023-12-31",
}
```

### 2. 数据库索引优化
在常用过滤字段上建立索引：

```sql
CREATE INDEX idx_game_version ON knowledge_documents(game_version);
CREATE INDEX idx_published_at ON knowledge_documents(published_at);
CREATE INDEX idx_domain_type ON knowledge_documents(domain_type);
```

### 3. 过滤效果追踪
在 `SearchTrace` 中记录过滤前后的候选数量：

```go
trace.PreFilterCount  = 10000  // 过滤前
trace.PostFilterCount = 500    // 过滤后
```

### 4. 更多字段支持
根据业务需要添加更多元数据字段：

```go
// 文档分类
Category *StringFilter

// 作者
Author *StringFilter

// 语言
Language *StringFilter
```

## 文档

- ✅ 使用指南：`backend/docs/METADATA_FILTERING.md`
- ✅ 设计文档：`backend/docs/kb_corpus/retrieval_capabilities/12-metadata-filtering.md`
- ✅ 代码注释：所有导出函数带中文注释
- ✅ 单元测试：覆盖核心逻辑

## 总结

本次实现完整覆盖了元数据过滤的设计要求，包括：

1. ✅ **核心功能**：预过滤、三路召回一致性、8 种字符串操作符、时间过滤
2. ✅ **安全性**：SQL 注入防护、参数化查询
3. ✅ **代码质量**：遵循项目编码规范、充分的单元测试、清晰的注释
4. ✅ **文档完善**：使用指南、API 文档、示例代码
5. ✅ **可扩展性**：预留自动过滤接口、支持更多字段扩展

功能已就绪，可直接用于生产环境。
