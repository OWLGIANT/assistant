# 元数据过滤功能使用指南

## 概述

元数据过滤功能允许在知识库检索**之前**按文档属性缩小搜索范围，实现更精准、更快速的检索。

**设计参考**：Dify、RAGFlow 的元数据过滤实现

**核心原理**：预过滤（Pre-filtering）— 先按结构化条件筛选文档，再在筛选后的范围内进行向量/关键词/图谱检索。

## 功能特性

### 支持的过滤类型

#### 1. 字符串类型过滤
支持以下 8 种操作符（参考 Dify）：

| 操作符 | 说明 | 示例 |
|--------|------|------|
| `eq` | 等于 | `game_version = "1.5.0"` |
| `ne` | 不等于 | `domain_type != "general"` |
| `contains` | 包含 | `title contains "API"` |
| `not_contains` | 不包含 | `title not contains "deprecated"` |
| `starts_with` | 以...开头 | `path starts with "/api/v2"` |
| `ends_with` | 以...结尾 | `path ends with ".md"` |
| `is_empty` | 字段为空 | `medical_source is empty` |
| `is_not_empty` | 字段不为空 | `medical_source is not empty` |

#### 2. 时间类型过滤
支持日期范围过滤（ISO 8601 格式：`YYYY-MM-DD`）：

- `published_after`: 发布日期 >= 指定日期
- `published_before`: 发布日期 <= 指定日期
- `medical_reviewed_after`: 医疗审核日期 >= 指定日期
- `medical_reviewed_before`: 医疗审核日期 <= 指定日期

### 支持的字段

#### 通用字段
- `domain_type`: 领域类型（如 `general`, `game`, `medical`）

#### 游戏领域字段
- `game_version`: 游戏版本（如 `1.5.0`, `2.0.0`）
- `game_platform`: 游戏平台（如 `PC`, `Mobile`, `Console`）
- `published_at`: 发布日期

#### 医疗领域字段
- `medical_source`: 来源机构（如 `Mayo Clinic`, `NIH`）
- `medical_reviewer`: 审核人
- `medical_reviewed_at`: 审核日期

## 使用方式

### 1. 通过检索 API（带 Override）

```go
package main

import (
    "context"
    "github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

func searchWithFilter(retriever *retrieve.Retriever, userID string, kbIDs []int64) {
    // 场景：只检索 1.5.0 版本、PC 平台、2024年后发布的文档
    filter := &retrieve.MetadataFilter{
        GameVersion: &retrieve.StringFilter{
            Operator: "eq",
            Value:    "1.5.0",
        },
        GamePlatform: &retrieve.StringFilter{
            Operator: "contains",
            Value:    "PC",
        },
        PublishedAfter: ptrString("2024-01-01"),
    }
    
    overrides := retrieve.RetrievalOverrides{
        MetadataFilter: filter,
        IncludeTrace:   true, // 开启追踪，查看过滤效果
    }
    
    result := retriever.RetrieveKnowledgeWithOverrides(
        context.Background(),
        "新功能有哪些",
        userID,
        kbIDs,
        overrides,
    )
    
    // result.Chunks 只包含符合过滤条件的文档片段
}

func ptrString(s string) *string {
    return &s
}
```

### 2. 典型场景示例

#### 场景 1：只检索最新版本文档
```go
filter := &retrieve.MetadataFilter{
    GameVersion: &retrieve.StringFilter{
        Operator: "eq",
        Value:    "2.0.0", // 最新版本
    },
}
```

#### 场景 2：排除草稿和旧版本
```go
filter := &retrieve.MetadataFilter{
    PublishedAfter: ptrString("2024-01-01"), // 2024年后发布
}
```

#### 场景 3：只检索经过医疗审核的内容
```go
filter := &retrieve.MetadataFilter{
    MedicalSource: &retrieve.StringFilter{
        Operator: "is_not_empty", // 有来源机构
    },
    MedicalReviewedAt: &retrieve.StringFilter{
        Operator: "is_not_empty", // 已审核
    },
}
```

#### 场景 4：多条件组合（AND 关系）
```go
filter := &retrieve.MetadataFilter{
    // 条件1：游戏版本 = 1.5.0
    GameVersion: &retrieve.StringFilter{
        Operator: "eq",
        Value:    "1.5.0",
    },
    // 条件2：平台包含 PC
    GamePlatform: &retrieve.StringFilter{
        Operator: "contains",
        Value:    "PC",
    },
    // 条件3：2024年后发布
    PublishedAfter: ptrString("2024-01-01"),
}
// 三个条件必须同时满足（AND）
```

## 实现细节

### 预过滤机制

过滤条件在三路召回（向量、关键词、图谱）中**同时生效**：

```
用户查询 → 元数据预过滤 → 向量召回（已过滤）
                     ├→ 关键词召回（已过滤）
                     └→ 图谱召回（已过滤）
                       → RRF 融合 → Rerank → 最终结果
```

**优势**：
- ✅ 更快：搜索空间更小
- ✅ 更准：先用结构化条件过滤，再用语义检索
- ✅ 更省：向量计算量减少

### SQL 实现

向量召回示例：
```sql
SELECT c.*, d.path, d.title, ...
FROM knowledge_chunks c
JOIN knowledge_documents d ON d.id = c.document_id
JOIN knowledge_bases kb ON kb.id = d.knowledge_base_id
WHERE c.embedding_model = ?
  AND d.status = 'ready'
  AND kb.enabled = true
  AND d.knowledge_base_id IN (?)
  -- 元数据过滤条件（动态追加）
  AND d.game_version = ?              -- GameVersion 过滤
  AND d.game_platform LIKE ?          -- GamePlatform 过滤
  AND d.published_at >= ?             -- PublishedAfter 过滤
ORDER BY (c.embedding <=> ?) ASC
LIMIT ?
```

### 过滤条件验证

过滤前后的候选数量会记录在 `SearchTrace` 中，便于诊断"过滤过严导致无结果"的问题。

## 注意事项

### 1. 权限过滤必须手动设置
权限相关的过滤条件应由**系统强制添加**，不能依赖大模型推断：

```go
// ❌ 错误：不要依赖大模型推断权限
// "帮我找技术部的文档" → 大模型推断 department = "tech"

// ✅ 正确：系统根据当前用户强制添加
filter := &retrieve.MetadataFilter{
    // 系统从用户 session 中读取部门
    // 强制限定只能访问本部门文档
}
```

### 2. 避免过滤过严
过滤条件不宜过多、过严，否则可能没有结果：

```go
// ⚠️ 可能过严
filter := &retrieve.MetadataFilter{
    GameVersion:    eq("1.5.0"),
    GamePlatform:   eq("PC"),
    PublishedAfter: "2024-12-01",
    // ... 更多条件
}
// 建议：先用宽松条件，观察候选数量，再逐步收紧
```

### 3. 元数据取值要规范
同一类属性应使用统一的取值，避免"欧盟"、"EU"、"eu"并存：

```go
// ❌ 不规范
game_platform: "pc", "PC", "个人电脑"

// ✅ 规范
game_platform: "PC" (统一使用大写)
```

### 4. 三路召回必须一致
元数据过滤对向量、关键词、图谱三路召回**同时生效**，确保过滤一致性。

## 性能优化建议

1. **数据库索引**：在常用过滤字段上建立索引
   ```sql
   CREATE INDEX idx_game_version ON knowledge_documents(game_version);
   CREATE INDEX idx_published_at ON knowledge_documents(published_at);
   ```

2. **监控过滤效果**：通过 `IncludeTrace: true` 查看过滤前后的候选数量
   ```go
   trace.Search.Channels["vector"].Count // 向量召回数量
   trace.Search.Fusion.CandidateCount    // 融合后数量
   ```

3. **缓存过滤结果**：对于固定的过滤条件（如"只检索最新版本"），可以缓存过滤后的文档 ID 列表

## 未来扩展

### 自动过滤（需要调用大模型）

让大模型根据用户问题推断过滤条件：

```
用户："去年的退货政策"
大模型推断：PublishedAfter = "2024-01-01", PublishedBefore = "2024-12-31"
```

**实现建议**：与查询规划（`queryplan`）合并为一次大模型调用，避免重复开销。

**安全提示**：权限过滤仍必须手动设置，不能依赖大模型。

## 参考文档

- 设计文档：`backend/docs/kb_corpus/retrieval_capabilities/12-metadata-filtering.md`
- Dify 文档：https://docs.dify.ai/zh/use-dify/knowledge/metadata
- RAGFlow 文档：https://ragflow.com.cn/docs/chat_configuration

## 相关代码

- 类型定义：`pkg/knowledge/retrieve/metadata_filter.go`
- Store 层实现：`internal/store/metadata_filter.go`
- 三路召回：`internal/store/knowledge.go`, `internal/store/knowledge_search.go`
- 单元测试：`*_test.go`
