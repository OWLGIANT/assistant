# 记忆管理 UI 设计方案

## 📋 目录
- [概述](#概述)
- [主流方案研究](#主流方案研究)
- [核心功能](#核心功能)
- [数据模型设计](#数据模型设计)
- [API 设计](#api-设计)
- [实现步骤](#实现步骤)
- [前端界面](#前端界面)

---

## 概述

### 目标
为用户提供可视化的长期记忆管理界面，支持：
1. **查看记忆**：浏览所有记忆条目
2. **编辑记忆**：手动修正或增强记忆
3. **删除记忆**：移除错误或过时的记忆
4. **记忆来源**：追溯记忆来自哪次对话
5. **记忆激活**：查看记忆何时被召回使用

### 参考项目
1. **Mem0** - 专注记忆管理的开源项目
   - GitHub: `mem0ai/mem0`
   - 核心特性：记忆图谱、自动去重、相似度搜索

2. **ChatGPT Memory** - OpenAI 官方记忆功能
   - 特点：自动提取、主动展示、用户可删除

3. **Coze/扣子** - 国内 Agent 平台记忆管理
   - 特点：记忆分类、优先级、过期机制

4. **LangChain Memory** - 记忆抽象层
   - GitHub: `langchain-ai/langchain`
   - 源码：`libs/langchain/langchain/memory/`

---

## 主流方案研究

### 1. Mem0 的记忆架构

**核心概念**：
```python
# 记忆条目
class Memory:
    id: str
    user_id: str
    content: str                    # 记忆内容
    memory_type: str                # "fact", "preference", "event"
    
    # 元数据
    source: dict                    # 来源信息
    confidence: float               # 置信度 0-1
    importance: float               # 重要性 0-1
    
    # 关联
    related_memories: List[str]     # 相关记忆 ID
    tags: List[str]                 # 标签
    
    # 时间
    created_at: datetime
    updated_at: datetime
    last_accessed_at: datetime
    access_count: int
    
    # 状态
    status: str                     # "active", "archived", "deleted"
```

**记忆提取流程**：
```python
def extract_memories(conversation_history: List[Message]) -> List[Memory]:
    # 1. LLM 提取记忆点
    prompt = f"""
    从以下对话中提取用户的长期记忆（事实、偏好、重要信息）：
    {conversation_history}
    
    以 JSON 格式输出：
    [
      {{"content": "...", "type": "fact", "confidence": 0.9}},
      {{"content": "...", "type": "preference", "confidence": 0.8}}
    ]
    """
    
    extracted = llm.complete(prompt)
    
    # 2. 去重：与现有记忆比较
    for memory in extracted:
        similar = find_similar_memories(memory.content, threshold=0.85)
        if similar:
            # 合并或更新
            merge_memory(similar, memory)
        else:
            # 新增
            create_memory(memory)
```

**记忆召回**：
```python
def recall_memories(query: str, limit: int = 5) -> List[Memory]:
    # 1. 向量相似度搜索
    query_embedding = embed(query)
    candidates = vector_search(query_embedding, top_k=20)
    
    # 2. 重排序（考虑时效性、重要性、访问频率）
    scored = []
    for mem in candidates:
        score = (
            mem.similarity * 0.5 +
            mem.importance * 0.3 +
            recency_score(mem) * 0.1 +
            frequency_score(mem) * 0.1
        )
        scored.append((score, mem))
    
    scored.sort(reverse=True)
    
    # 3. 更新访问信息
    for _, mem in scored[:limit]:
        mem.last_accessed_at = now()
        mem.access_count += 1
        mem.save()
    
    return [mem for _, mem in scored[:limit]]
```

---

### 2. ChatGPT Memory UI

**界面特点**：
```
┌─────────────────────────────────────────┐
│ Memory                                  │
├─────────────────────────────────────────┤
│ 🔍 搜索记忆...                          │
├─────────────────────────────────────────┤
│ 📝 你的记忆 (45)                        │
│                                         │
│ ┌─────────────────────────────────────┐ │
│ │ 👤 你是一名软件工程师               │ │
│ │    来源: 2024-01-15 对话            │ │
│ │    使用: 23 次                      │ │
│ │    [编辑] [删除]                    │ │
│ └─────────────────────────────────────┘ │
│                                         │
│ ┌─────────────────────────────────────┐ │
│ │ 💼 你在做一个 AI 助手项目           │ │
│ │    来源: 2024-01-10 对话            │ │
│ │    使用: 15 次                      │ │
│ │    [编辑] [删除]                    │ │
│ └─────────────────────────────────────┘ │
└─────────────────────────────────────────┘
```

**核心功能**：
1. **自动记忆**：对话中自动提取
2. **手动添加**：用户主动添加记忆
3. **删除确认**：删除时询问确认
4. **来源追溯**：点击可跳转到源对话

---

### 3. Coze 的记忆分类

**记忆类型**：
```typescript
enum MemoryType {
  FACT = "fact",           // 事实：用户是程序员
  PREFERENCE = "preference", // 偏好：喜欢简洁的代码
  EVENT = "event",         // 事件：上周部署了新版本
  SKILL = "skill",         // 技能：擅长 Go 语言
  GOAL = "goal",           // 目标：学习机器学习
}

enum MemoryPriority {
  HIGH = "high",     // 高优先级：每次对话都考虑
  MEDIUM = "medium", // 中优先级：相关时考虑
  LOW = "low",       // 低优先级：很少使用
}
```

**过期机制**：
```typescript
interface MemoryExpiryPolicy {
  expiryType: "never" | "after_days" | "after_access";
  expiryValue?: number;
}

// 示例
const memory: Memory = {
  content: "正在学习 Python",
  expiry: {
    expiryType: "after_days",
    expiryValue: 90  // 90 天后过期
  }
};
```

---

### 4. LangChain Memory 抽象

**记忆类型**：
```python
# 1. 对话缓冲记忆
class ConversationBufferMemory(BaseMemory):
    """保留最近 N 条消息"""
    buffer_size: int = 10

# 2. 对话摘要记忆
class ConversationSummaryMemory(BaseMemory):
    """定期总结对话历史"""
    llm: BaseLLM
    
    def summarize(self, messages: List[Message]) -> str:
        return self.llm.summarize(messages)

# 3. 实体记忆
class EntityMemory(BaseMemory):
    """提取和跟踪对话中的实体"""
    entities: Dict[str, str]  # {"John": "is a developer"}

# 4. 知识图谱记忆
class KnowledgeGraphMemory(BaseMemory):
    """构建实体关系图"""
    graph: nx.DiGraph
```

**统一接口**：
```python
class BaseMemory(ABC):
    @abstractmethod
    def save_context(self, inputs: dict, outputs: dict):
        """保存对话上下文"""
    
    @abstractmethod
    def load_memory_variables(self, inputs: dict) -> dict:
        """加载相关记忆"""
    
    @abstractmethod
    def clear(self):
        """清空记忆"""
```

---

## 核心功能

### 1. 记忆浏览

**功能**：
- 分页列表展示所有记忆
- 按类型/标签筛选
- 搜索记忆内容
- 排序（时间/重要性/使用频率）

---

### 2. 记忆编辑

**支持操作**：
- 修改记忆内容
- 调整重要性等级
- 添加/删除标签
- 修改记忆类型

---

### 3. 记忆删除

**删除策略**：
- 软删除：标记为 `deleted`，可恢复
- 硬删除：物理删除（需二次确认）
- 批量删除：选择多条记忆删除

---

### 4. 记忆来源追溯

**来源信息**：
- 源会话 ID
- 源消息 ID
- 创建时间
- 提取原因

**跳转功能**：
- 点击来源可跳转到原始对话
- 高亮显示相关消息

---

### 5. 记忆激活历史

**记录内容**：
- 何时被召回
- 在哪次对话中使用
- 召回原因（相似度）
- 是否有效

---

## 数据模型设计

### 现有模型（已实现）

```go
// internal/models/models.go

type UserMemory struct {
    ID              int64            `gorm:"primaryKey;autoIncrement"`
    UserID          string           `gorm:"type:varchar(64);index;not null"`
    Content         string           `gorm:"type:text;not null"`
    MemoryType      string           `gorm:"type:varchar(32);not null"`  // "fact", "preference"
    
    // 来源
    SourceKind      string           `gorm:"type:varchar(32)"`  // "chat", "manual"
    SourceSessionID string           `gorm:"type:varchar(36)"`
    SourceMessageID *int64
    
    // 状态
    Status          string           `gorm:"type:varchar(16);not null"` // "active", "tentative", "deleted"
    
    // 向量
    Embedding       *pgvector.Vector `gorm:"type:vector(1536)"`
    
    CreatedAt       time.Time        `gorm:"index;not null"`
    UpdatedAt       time.Time        `gorm:"not null"`
}
```

---

### 新增字段（扩展）

**需要添加的字段**：
```go
type UserMemory struct {
    // ... 现有字段 ...
    
    // 元数据
    Importance      float64          `gorm:"type:double precision;default:0.5"` // 0-1
    Confidence      float64          `gorm:"type:double precision;default:1.0"` // 0-1
    
    // 标签
    Tags            datatypes.JSON   `gorm:"type:json;default:'[]'"`
    
    // 访问统计
    AccessCount     int              `gorm:"default:0"`
    LastAccessedAt  *time.Time
    
    // 过期
    ExpiresAt       *time.Time       `gorm:"index"`
    
    // 关联
    RelatedMemories datatypes.JSON   `gorm:"type:json;default:'[]'"` // 相关记忆 ID 数组
}
```

**Migration**：
```sql
-- 添加新字段
ALTER TABLE user_memory ADD COLUMN importance DOUBLE PRECISION DEFAULT 0.5;
ALTER TABLE user_memory ADD COLUMN confidence DOUBLE PRECISION DEFAULT 1.0;
ALTER TABLE user_memory ADD COLUMN tags JSON DEFAULT '[]';
ALTER TABLE user_memory ADD COLUMN access_count INTEGER DEFAULT 0;
ALTER TABLE user_memory ADD COLUMN last_accessed_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE user_memory ADD COLUMN expires_at TIMESTAMP WITH TIME ZONE;
ALTER TABLE user_memory ADD COLUMN related_memories JSON DEFAULT '[]';

-- 添加索引
CREATE INDEX idx_user_memory_expires_at ON user_memory(expires_at) WHERE expires_at IS NOT NULL;
CREATE INDEX idx_user_memory_importance ON user_memory(importance DESC);
```

---

### 新增表：记忆激活历史（memory_activations）

```go
type MemoryActivation struct {
    ID              int64     `gorm:"primaryKey;autoIncrement"`
    MemoryID        int64     `gorm:"index;not null"`
    
    // 激活上下文
    SessionID       string    `gorm:"type:varchar(36);index;not null"`
    MessageID       int64     `gorm:"index;not null"`
    Query           string    `gorm:"type:text"`
    
    // 相似度
    Similarity      float64   `gorm:"type:double precision"`
    Rank            int       `gorm:"not null"`  // 在召回结果中的排名
    
    // 有效性
    WasUseful       *bool     // 用户反馈：这条记忆是否有用
    
    CreatedAt       time.Time `gorm:"index;not null"`
}
```

**作用**：
- 追踪记忆使用情况
- 分析记忆有效性
- 优化召回算法

---

## API 设计

### 1. 获取记忆列表

```
GET /api/v1/memories

Query:
  - page: int (default: 1)
  - page_size: int (default: 20)
  - type: string (optional) - "fact", "preference", "event"
  - status: string (optional) - "active", "tentative", "deleted"
  - tags: string[] (optional) - 标签筛选
  - search: string (optional) - 搜索内容
  - sort: string (optional) - "created_at", "importance", "access_count"
  - order: string (optional) - "asc", "desc"

Response:
{
  "memories": [
    {
      "id": 123,
      "content": "用户是一名软件工程师",
      "memory_type": "fact",
      "importance": 0.9,
      "confidence": 0.95,
      "tags": ["职业", "背景"],
      "source": {
        "kind": "chat",
        "session_id": "sess_123",
        "message_id": 456,
        "created_at": "2024-01-15T10:30:00Z"
      },
      "stats": {
        "access_count": 23,
        "last_accessed_at": "2024-01-20T14:20:00Z"
      },
      "status": "active",
      "created_at": "2024-01-15T10:30:00Z",
      "updated_at": "2024-01-15T10:30:00Z"
    }
  ],
  "pagination": {
    "page": 1,
    "page_size": 20,
    "total": 45,
    "total_pages": 3
  }
}
```

---

### 2. 获取单条记忆详情

```
GET /api/v1/memories/:memory_id

Response:
{
  "id": 123,
  "content": "用户是一名软件工程师",
  "memory_type": "fact",
  "importance": 0.9,
  "confidence": 0.95,
  "tags": ["职业", "背景"],
  
  "source": {
    "kind": "chat",
    "session_id": "sess_123",
    "message_id": 456,
    "conversation_snippet": "用户: 我是一名软件工程师，主要写 Go..."
  },
  
  "stats": {
    "access_count": 23,
    "last_accessed_at": "2024-01-20T14:20:00Z"
  },
  
  "related_memories": [
    {
      "id": 124,
      "content": "擅长 Go 语言和 Python",
      "similarity": 0.85
    }
  ],
  
  "activations": [
    {
      "session_id": "sess_125",
      "message_id": 789,
      "query": "帮我写个 Go 代码",
      "similarity": 0.92,
      "created_at": "2024-01-20T14:20:00Z"
    }
  ],
  
  "created_at": "2024-01-15T10:30:00Z",
  "updated_at": "2024-01-15T10:30:00Z"
}
```

---

### 3. 手动添加记忆

```
POST /api/v1/memories

Body:
{
  "content": "用户喜欢简洁的代码风格",
  "memory_type": "preference",
  "importance": 0.8,
  "tags": ["编码风格", "偏好"],
  "expires_at": "2025-01-15T00:00:00Z"  // optional
}

Response:
{
  "id": 150,
  "content": "用户喜欢简洁的代码风格",
  "memory_type": "preference",
  "importance": 0.8,
  "confidence": 1.0,
  "tags": ["编码风格", "偏好"],
  "source": {
    "kind": "manual"
  },
  "status": "active",
  "created_at": "2024-01-21T10:00:00Z"
}
```

---

### 4. 更新记忆

```
PATCH /api/v1/memories/:memory_id

Body:
{
  "content": "用户是一名资深软件工程师",  // optional
  "importance": 0.95,                    // optional
  "tags": ["职业", "背景", "资深"],      // optional
  "memory_type": "fact"                  // optional
}

Response:
{
  "id": 123,
  "content": "用户是一名资深软件工程师",
  "importance": 0.95,
  "tags": ["职业", "背景", "资深"],
  "updated_at": "2024-01-21T10:30:00Z"
}
```

---

### 5. 删除记忆

```
DELETE /api/v1/memories/:memory_id?hard=false

Query:
  - hard: bool (default: false) - true=物理删除, false=软删除

Response:
{
  "success": true,
  "deleted": true
}
```

**软删除**：
```go
func (s *Store) SoftDeleteMemory(memoryID int64) error {
    return s.db.Model(&models.UserMemory{}).
        Where("id = ?", memoryID).
        Update("status", "deleted").Error
}
```

**硬删除**：
```go
func (s *Store) HardDeleteMemory(memoryID int64) error {
    return s.db.Delete(&models.UserMemory{}, memoryID).Error
}
```

---

### 6. 批量删除记忆

```
POST /api/v1/memories/batch-delete

Body:
{
  "memory_ids": [123, 124, 125],
  "hard": false
}

Response:
{
  "success": true,
  "deleted_count": 3
}
```

---

### 7. 搜索记忆

```
GET /api/v1/memories/search?q=软件工程师&limit=10

Response:
{
  "results": [
    {
      "id": 123,
      "content": "用户是一名软件工程师",
      "similarity": 0.95,
      "highlight": "用户是一名<mark>软件工程师</mark>"
    }
  ]
}
```

---

### 8. 记忆统计

```
GET /api/v1/memories/stats

Response:
{
  "total_count": 45,
  "by_type": {
    "fact": 20,
    "preference": 15,
    "event": 10
  },
  "by_status": {
    "active": 40,
    "tentative": 5,
    "deleted": 0
  },
  "most_accessed": [
    {
      "id": 123,
      "content": "用户是一名软件工程师",
      "access_count": 23
    }
  ],
  "recent_activations": [
    {
      "memory_id": 123,
      "session_id": "sess_125",
      "created_at": "2024-01-20T14:20:00Z"
    }
  ]
}
```

---

## 实现步骤

### Phase 1: 数据模型扩展（1 天）

#### 1. Migration
```go
// migrations/xxx_extend_user_memory.go

func (m *Migration) Up(tx *gorm.DB) error {
    // 添加字段
    sqls := []string{
        "ALTER TABLE user_memory ADD COLUMN importance DOUBLE PRECISION DEFAULT 0.5",
        "ALTER TABLE user_memory ADD COLUMN confidence DOUBLE PRECISION DEFAULT 1.0",
        "ALTER TABLE user_memory ADD COLUMN tags JSON DEFAULT '[]'",
        "ALTER TABLE user_memory ADD COLUMN access_count INTEGER DEFAULT 0",
        "ALTER TABLE user_memory ADD COLUMN last_accessed_at TIMESTAMP WITH TIME ZONE",
        "ALTER TABLE user_memory ADD COLUMN expires_at TIMESTAMP WITH TIME ZONE",
        "ALTER TABLE user_memory ADD COLUMN related_memories JSON DEFAULT '[]'",
        
        // 索引
        "CREATE INDEX idx_user_memory_importance ON user_memory(importance DESC)",
        "CREATE INDEX idx_user_memory_access_count ON user_memory(access_count DESC)",
    }
    
    for _, sql := range sqls {
        if err := tx.Exec(sql).Error; err != nil {
            return err
        }
    }
    
    return nil
}
```

#### 2. 创建激活历史表
```go
func (m *Migration) CreateMemoryActivationsTable(tx *gorm.DB) error {
    return tx.AutoMigrate(&models.MemoryActivation{})
}
```

---

### Phase 2: Store 层实现（1-2 天）

```go
// internal/store/memory.go

type MemoryStoreMixin struct{}

// ListMemories 获取记忆列表
func (s *Store) ListMemories(req ListMemoriesRequest) ([]*models.UserMemory, int64, error) {
    query := s.db.Model(&models.UserMemory{}).
        Where("user_id = ?", req.UserID)
    
    // 筛选
    if req.Type != "" {
        query = query.Where("memory_type = ?", req.Type)
    }
    if req.Status != "" {
        query = query.Where("status = ?", req.Status)
    } else {
        query = query.Where("status != ?", "deleted")  // 默认不显示已删除
    }
    
    if len(req.Tags) > 0 {
        query = query.Where("tags @> ?", datatypes.JSON(req.Tags))
    }
    
    if req.Search != "" {
        query = query.Where("content ILIKE ?", "%"+req.Search+"%")
    }
    
    // 过期筛选
    query = query.Where("expires_at IS NULL OR expires_at > ?", time.Now())
    
    // 总数
    var total int64
    if err := query.Count(&total).Error; err != nil {
        return nil, 0, err
    }
    
    // 排序
    sortField := "created_at"
    if req.Sort != "" {
        sortField = req.Sort
    }
    order := "DESC"
    if req.Order == "asc" {
        order = "ASC"
    }
    query = query.Order(fmt.Sprintf("%s %s", sortField, order))
    
    // 分页
    offset := (req.Page - 1) * req.PageSize
    query = query.Offset(offset).Limit(req.PageSize)
    
    var memories []*models.UserMemory
    err := query.Find(&memories).Error
    return memories, total, err
}

// GetMemoryWithDetails 获取记忆详情（含关联信息）
func (s *Store) GetMemoryWithDetails(memoryID int64, userID string) (*MemoryDetails, error) {
    var memory models.UserMemory
    err := s.db.Where("id = ? AND user_id = ?", memoryID, userID).
        First(&memory).Error
    if err != nil {
        return nil, err
    }
    
    // 获取激活历史
    var activations []*models.MemoryActivation
    _ = s.db.Where("memory_id = ?", memoryID).
        Order("created_at DESC").
        Limit(10).
        Find(&activations).Error
    
    // 获取关联记忆
    var relatedIDs []int64
    _ = json.Unmarshal(memory.RelatedMemories, &relatedIDs)
    
    var relatedMemories []*models.UserMemory
    if len(relatedIDs) > 0 {
        _ = s.db.Where("id IN ?", relatedIDs).Find(&relatedMemories).Error
    }
    
    return &MemoryDetails{
        Memory:          &memory,
        Activations:     activations,
        RelatedMemories: relatedMemories,
    }, nil
}

// UpdateMemory 更新记忆
func (s *Store) UpdateMemory(memoryID int64, userID string, updates map[string]interface{}) error {
    updates["updated_at"] = time.Now()
    
    return s.db.Model(&models.UserMemory{}).
        Where("id = ? AND user_id = ?", memoryID, userID).
        Updates(updates).Error
}

// RecordMemoryActivation 记录记忆激活
func (s *Store) RecordMemoryActivation(activation *models.MemoryActivation) error {
    // 1. 创建激活记录
    if err := s.db.Create(activation).Error; err != nil {
        return err
    }
    
    // 2. 更新记忆的访问统计
    return s.db.Model(&models.UserMemory{}).
        Where("id = ?", activation.MemoryID).
        Updates(map[string]interface{}{
            "access_count":      gorm.Expr("access_count + 1"),
            "last_accessed_at":  time.Now(),
        }).Error
}

// SearchMemories 语义搜索记忆
func (s *Store) SearchMemories(userID string, queryEmbedding []float32, limit int) ([]*models.UserMemory, error) {
    var memories []*models.UserMemory
    
    // 使用 pgvector 的余弦相似度搜索
    err := s.db.Raw(`
        SELECT *, 1 - (embedding <=> ?) AS similarity
        FROM user_memory
        WHERE user_id = ? AND status = 'active'
          AND (expires_at IS NULL OR expires_at > NOW())
        ORDER BY embedding <=> ?
        LIMIT ?
    `, pgvector.NewVector(queryEmbedding), userID, pgvector.NewVector(queryEmbedding), limit).
        Scan(&memories).Error
    
    return memories, err
}
```

---

### Phase 3: Service 层实现（1-2 天）

```go
// internal/services/memory_service.go

type MemoryService struct {
    store     *store.Store
    llm       *llm.Client
    embedding *llm.EmbeddingClient
}

// ListMemories 获取记忆列表
func (s *MemoryService) ListMemories(ctx context.Context, req ListMemoriesRequest) (*ListMemoriesResponse, error) {
    memories, total, err := s.store.ListMemories(req)
    if err != nil {
        return nil, err
    }
    
    return &ListMemoriesResponse{
        Memories:   memories,
        Total:      total,
        Page:       req.Page,
        PageSize:   req.PageSize,
        TotalPages: int(math.Ceil(float64(total) / float64(req.PageSize))),
    }, nil
}

// GetMemoryDetails 获取记忆详情
func (s *MemoryService) GetMemoryDetails(ctx context.Context, memoryID int64, userID string) (*MemoryDetailsResponse, error) {
    details, err := s.store.GetMemoryWithDetails(memoryID, userID)
    if err != nil {
        return nil, err
    }
    
    // 获取源对话片段
    if details.Memory.SourceSessionID != "" && details.Memory.SourceMessageID != nil {
        snippet, _ := s.getConversationSnippet(
            ctx,
            details.Memory.SourceSessionID,
            *details.Memory.SourceMessageID,
        )
        details.ConversationSnippet = snippet
    }
    
    return details, nil
}

// CreateMemory 手动创建记忆
func (s *MemoryService) CreateMemory(ctx context.Context, req CreateMemoryRequest) (*models.UserMemory, error) {
    // 1. 生成 embedding
    embedding, err := s.embedding.Embed(ctx, req.Content)
    if err != nil {
        return nil, err
    }
    
    // 2. 创建记忆
    memory := &models.UserMemory{
        UserID:     req.UserID,
        Content:    req.Content,
        MemoryType: req.MemoryType,
        Importance: req.Importance,
        Confidence: 1.0,  // 手动添加的记忆置信度为 1.0
        Tags:       datatypes.JSON(req.Tags),
        SourceKind: "manual",
        Status:     "active",
        Embedding:  pgvector.NewVector(embedding),
        ExpiresAt:  req.ExpiresAt,
    }
    
    if err := s.store.CreateMemory(memory); err != nil {
        return nil, err
    }
    
    return memory, nil
}

// UpdateMemory 更新记忆
func (s *MemoryService) UpdateMemory(ctx context.Context, memoryID int64, userID string, req UpdateMemoryRequest) error {
    updates := make(map[string]interface{})
    
    if req.Content != nil {
        updates["content"] = *req.Content
        
        // 重新生成 embedding
        embedding, err := s.embedding.Embed(ctx, *req.Content)
        if err != nil {
            return err
        }
        updates["embedding"] = pgvector.NewVector(embedding)
    }
    
    if req.Importance != nil {
        updates["importance"] = *req.Importance
    }
    
    if req.Tags != nil {
        updates["tags"] = datatypes.JSON(req.Tags)
    }
    
    if req.MemoryType != nil {
        updates["memory_type"] = *req.MemoryType
    }
    
    return s.store.UpdateMemory(memoryID, userID, updates)
}

// DeleteMemory 删除记忆
func (s *MemoryService) DeleteMemory(ctx context.Context, memoryID int64, userID string, hard bool) error {
    if hard {
        return s.store.HardDeleteMemory(memoryID)
    }
    return s.store.SoftDeleteMemory(memoryID)
}

// SearchMemories 搜索记忆
func (s *MemoryService) SearchMemories(ctx context.Context, userID string, query string, limit int) ([]*models.UserMemory, error) {
    // 生成查询 embedding
    queryEmbedding, err := s.embedding.Embed(ctx, query)
    if err != nil {
        return nil, err
    }
    
    return s.store.SearchMemories(userID, queryEmbedding, limit)
}

// GetMemoryStats 获取记忆统计
func (s *MemoryService) GetMemoryStats(ctx context.Context, userID string) (*MemoryStats, error) {
    return s.store.GetMemoryStats(userID)
}
```

---

### Phase 4: Handler 层实现（1 天）

```go
// internal/handlers/memory.go

type MemoryHandler struct {
    service *services.MemoryService
}

func NewMemoryHandler(service *services.MemoryService) *MemoryHandler {
    return &MemoryHandler{service: service}
}

// ListMemories godoc
// @Summary 获取记忆列表
// @Tags 记忆管理
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param page query int false "页码" default(1)
// @Param page_size query int false "每页数量" default(20)
// @Param type query string false "记忆类型"
// @Param status query string false "状态"
// @Param search query string false "搜索关键词"
// @Success 200 {object} response.Response{data=ListMemoriesResponse}
// @Router /api/v1/memories [get]
func (h *MemoryHandler) ListMemories(c *gin.Context) {
    userID := c.GetString("user_id")
    
    var req ListMemoriesRequest
    req.UserID = userID
    req.Page = c.GetInt("page")
    if req.Page == 0 {
        req.Page = 1
    }
    req.PageSize = c.GetInt("page_size")
    if req.PageSize == 0 {
        req.PageSize = 20
    }
    req.Type = c.Query("type")
    req.Status = c.Query("status")
    req.Search = c.Query("search")
    req.Sort = c.Query("sort")
    req.Order = c.Query("order")
    
    resp, err := h.service.ListMemories(c.Request.Context(), req)
    if err != nil {
        response.Error(c, http.StatusInternalServerError, "获取记忆列表失败")
        return
    }
    
    response.Success(c, resp)
}

// GetMemory godoc
// @Summary 获取记忆详情
// @Tags 记忆管理
// @Produce json
// @Security BearerAuth
// @Param memory_id path int true "记忆 ID"
// @Success 200 {object} response.Response{data=MemoryDetailsResponse}
// @Router /api/v1/memories/{memory_id} [get]
func (h *MemoryHandler) GetMemory(c *gin.Context) {
    userID := c.GetString("user_id")
    memoryID, _ := strconv.ParseInt(c.Param("memory_id"), 10, 64)
    
    details, err := h.service.GetMemoryDetails(c.Request.Context(), memoryID, userID)
    if err != nil {
        response.Error(c, http.StatusNotFound, "记忆不存在")
        return
    }
    
    response.Success(c, details)
}

// CreateMemory godoc
// @Summary 手动添加记忆
// @Tags 记忆管理
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param body body CreateMemoryRequest true "记忆内容"
// @Success 200 {object} response.Response{data=models.UserMemory}
// @Router /api/v1/memories [post]
func (h *MemoryHandler) CreateMemory(c *gin.Context) {
    userID := c.GetString("user_id")
    
    var req CreateMemoryRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        response.Error(c, http.StatusBadRequest, "参数错误")
        return
    }
    req.UserID = userID
    
    memory, err := h.service.CreateMemory(c.Request.Context(), req)
    if err != nil {
        response.Error(c, http.StatusInternalServerError, "创建记忆失败")
        return
    }
    
    response.Success(c, memory)
}

// UpdateMemory godoc
// @Summary 更新记忆
// @Tags 记忆管理
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param memory_id path int true "记忆 ID"
// @Param body body UpdateMemoryRequest true "更新内容"
// @Success 200 {object} response.Response
// @Router /api/v1/memories/{memory_id} [patch]
func (h *MemoryHandler) UpdateMemory(c *gin.Context) {
    userID := c.GetString("user_id")
    memoryID, _ := strconv.ParseInt(c.Param("memory_id"), 10, 64)
    
    var req UpdateMemoryRequest
    if err := c.ShouldBindJSON(&req); err != nil {
        response.Error(c, http.StatusBadRequest, "参数错误")
        return
    }
    
    err := h.service.UpdateMemory(c.Request.Context(), memoryID, userID, req)
    if err != nil {
        response.Error(c, http.StatusInternalServerError, "更新记忆失败")
        return
    }
    
    response.Success(c, nil)
}

// DeleteMemory godoc
// @Summary 删除记忆
// @Tags 记忆管理
// @Produce json
// @Security BearerAuth
// @Param memory_id path int true "记忆 ID"
// @Param hard query bool false "是否物理删除" default(false)
// @Success 200 {object} response.Response
// @Router /api/v1/memories/{memory_id} [delete]
func (h *MemoryHandler) DeleteMemory(c *gin.Context) {
    userID := c.GetString("user_id")
    memoryID, _ := strconv.ParseInt(c.Param("memory_id"), 10, 64)
    hard := c.Query("hard") == "true"
    
    err := h.service.DeleteMemory(c.Request.Context(), memoryID, userID, hard)
    if err != nil {
        response.Error(c, http.StatusInternalServerError, "删除记忆失败")
        return
    }
    
    response.Success(c, gin.H{"deleted": true})
}
```

---

### Phase 5: 路由注册（0.5 天）

```go
// internal/router/memory.go

func registerMemoryRoutes(v1 *gin.RouterGroup, h *handlers.MemoryHandler) {
    memories := v1.Group("/memories")
    {
        memories.GET("", h.ListMemories)
        memories.POST("", h.CreateMemory)
        memories.GET("/:memory_id", h.GetMemory)
        memories.PATCH("/:memory_id", h.UpdateMemory)
        memories.DELETE("/:memory_id", h.DeleteMemory)
        
        memories.GET("/search", h.SearchMemories)
        memories.GET("/stats", h.GetMemoryStats)
        memories.POST("/batch-delete", h.BatchDeleteMemories)
    }
}
```

---

### Phase 6: 前端实现（2-3 天）

见下节。

---

## 前端界面

### 1. 记忆管理页面

**路径**: `frontend/src/pages/memory/MemoryPage.tsx`

**完整实现**：
```tsx
import React, { useState } from 'react';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { 
  Table, Button, Tag, Input, Select, Modal, Form, 
  message, Space, Tooltip, Popconfirm 
} from 'antd';
import { 
  EditOutlined, DeleteOutlined, EyeOutlined, 
  PlusOutlined, SearchOutlined 
} from '@ant-design/icons';
import api from '@/services/api';

const MemoryPage: React.FC = () => {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [filters, setFilters] = useState({
    type: '',
    search: '',
    sort: 'created_at',
    order: 'desc',
  });
  const [selectedMemory, setSelectedMemory] = useState<Memory | null>(null);
  const [modalVisible, setModalVisible] = useState(false);
  const [detailVisible, setDetailVisible] = useState(false);
  
  const queryClient = useQueryClient();
  
  // 获取记忆列表
  const { data, isLoading } = useQuery(
    ['memories', page, pageSize, filters],
    () => api.get('/api/v1/memories', {
      params: { page, page_size: pageSize, ...filters }
    })
  );
  
  // 删除记忆
  const deleteMutation = useMutation(
    (id: number) => api.delete(`/api/v1/memories/${id}`),
    {
      onSuccess: () => {
        message.success('删除成功');
        queryClient.invalidateQueries(['memories']);
      },
    }
  );
  
  // 表格列定义
  const columns = [
    {
      title: '内容',
      dataIndex: 'content',
      key: 'content',
      width: '40%',
      ellipsis: true,
      render: (text: string) => (
        <Tooltip title={text}>
          <span>{text}</span>
        </Tooltip>
      ),
    },
    {
      title: '类型',
      dataIndex: 'memory_type',
      key: 'memory_type',
      width: '10%',
      render: (type: string) => {
        const colorMap = {
          fact: 'blue',
          preference: 'green',
          event: 'orange',
          skill: 'purple',
          goal: 'red',
        };
        return <Tag color={colorMap[type]}>{type}</Tag>;
      },
    },
    {
      title: '重要性',
      dataIndex: 'importance',
      key: 'importance',
      width: '10%',
      render: (importance: number) => (
        <span>{(importance * 100).toFixed(0)}%</span>
      ),
    },
    {
      title: '使用次数',
      dataIndex: ['stats', 'access_count'],
      key: 'access_count',
      width: '10%',
    },
    {
      title: '创建时间',
      dataIndex: 'created_at',
      key: 'created_at',
      width: '15%',
      render: (time: string) => new Date(time).toLocaleString(),
    },
    {
      title: '操作',
      key: 'actions',
      width: '15%',
      render: (_: any, record: Memory) => (
        <Space>
          <Tooltip title="查看详情">
            <Button
              type="text"
              icon={<EyeOutlined />}
              onClick={() => handleViewDetails(record)}
            />
          </Tooltip>
          <Tooltip title="编辑">
            <Button
              type="text"
              icon={<EditOutlined />}
              onClick={() => handleEdit(record)}
            />
          </Tooltip>
          <Popconfirm
            title="确定要删除这条记忆吗？"
            onConfirm={() => deleteMutation.mutate(record.id)}
          >
            <Button type="text" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </Space>
      ),
    },
  ];
  
  const handleViewDetails = async (memory: Memory) => {
    const details = await api.get(`/api/v1/memories/${memory.id}`);
    setSelectedMemory(details);
    setDetailVisible(true);
  };
  
  const handleEdit = (memory: Memory) => {
    setSelectedMemory(memory);
    setModalVisible(true);
  };
  
  return (
    <div className="memory-page">
      <div className="page-header">
        <h1>记忆管理</h1>
        <Button
          type="primary"
          icon={<PlusOutlined />}
          onClick={() => {
            setSelectedMemory(null);
            setModalVisible(true);
          }}
        >
          添加记忆
        </Button>
      </div>
      
      <div className="filters">
        <Input
          placeholder="搜索记忆内容..."
          prefix={<SearchOutlined />}
          style={{ width: 300 }}
          value={filters.search}
          onChange={e => setFilters({ ...filters, search: e.target.value })}
        />
        
        <Select
          placeholder="类型"
          style={{ width: 120 }}
          value={filters.type}
          onChange={type => setFilters({ ...filters, type })}
          allowClear
        >
          <Select.Option value="fact">事实</Select.Option>
          <Select.Option value="preference">偏好</Select.Option>
          <Select.Option value="event">事件</Select.Option>
          <Select.Option value="skill">技能</Select.Option>
          <Select.Option value="goal">目标</Select.Option>
        </Select>
        
        <Select
          placeholder="排序"
          style={{ width: 150 }}
          value={`${filters.sort}_${filters.order}`}
          onChange={value => {
            const [sort, order] = value.split('_');
            setFilters({ ...filters, sort, order });
          }}
        >
          <Select.Option value="created_at_desc">最新创建</Select.Option>
          <Select.Option value="created_at_asc">最早创建</Select.Option>
          <Select.Option value="importance_desc">重要性↓</Select.Option>
          <Select.Option value="access_count_desc">使用频率↓</Select.Option>
        </Select>
      </div>
      
      <Table
        columns={columns}
        dataSource={data?.memories || []}
        loading={isLoading}
        rowKey="id"
        pagination={{
          current: page,
          pageSize: pageSize,
          total: data?.pagination.total || 0,
          onChange: (p, ps) => {
            setPage(p);
            setPageSize(ps);
          },
          showSizeChanger: true,
          showTotal: (total) => `共 ${total} 条记忆`,
        }}
      />
      
      {/* 编辑/添加记忆对话框 */}
      <MemoryModal
        visible={modalVisible}
        memory={selectedMemory}
        onClose={() => setModalVisible(false)}
        onSuccess={() => {
          setModalVisible(false);
          queryClient.invalidateQueries(['memories']);
        }}
      />
      
      {/* 记忆详情对话框 */}
      <MemoryDetailModal
        visible={detailVisible}
        memory={selectedMemory}
        onClose={() => setDetailVisible(false)}
      />
    </div>
  );
};

export default MemoryPage;
```

---

### 2. 记忆编辑/添加对话框

```tsx
interface MemoryModalProps {
  visible: boolean;
  memory: Memory | null;
  onClose: () => void;
  onSuccess: () => void;
}

const MemoryModal: React.FC<MemoryModalProps> = ({
  visible,
  memory,
  onClose,
  onSuccess,
}) => {
  const [form] = Form.useForm();
  
  const mutation = useMutation(
    (values: any) => {
      if (memory) {
        return api.patch(`/api/v1/memories/${memory.id}`, values);
      } else {
        return api.post('/api/v1/memories', values);
      }
    },
    {
      onSuccess: () => {
        message.success(memory ? '更新成功' : '添加成功');
        form.resetFields();
        onSuccess();
      },
    }
  );
  
  useEffect(() => {
    if (memory) {
      form.setFieldsValue(memory);
    } else {
      form.resetFields();
    }
  }, [memory, form]);
  
  const handleSubmit = () => {
    form.validateFields().then(values => {
      mutation.mutate(values);
    });
  };
  
  return (
    <Modal
      title={memory ? '编辑记忆' : '添加记忆'}
      open={visible}
      onCancel={onClose}
      onOk={handleSubmit}
      confirmLoading={mutation.isLoading}
      width={600}
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="content"
          label="记忆内容"
          rules={[{ required: true, message: '请输入记忆内容' }]}
        >
          <Input.TextArea rows={4} placeholder="例如：用户是一名软件工程师" />
        </Form.Item>
        
        <Form.Item
          name="memory_type"
          label="类型"
          initialValue="fact"
          rules={[{ required: true }]}
        >
          <Select>
            <Select.Option value="fact">事实</Select.Option>
            <Select.Option value="preference">偏好</Select.Option>
            <Select.Option value="event">事件</Select.Option>
            <Select.Option value="skill">技能</Select.Option>
            <Select.Option value="goal">目标</Select.Option>
          </Select>
        </Form.Item>
        
        <Form.Item
          name="importance"
          label="重要性"
          initialValue={0.5}
        >
          <Slider min={0} max={1} step={0.1} marks={{ 0: '低', 0.5: '中', 1: '高' }} />
        </Form.Item>
        
        <Form.Item name="tags" label="标签">
          <Select mode="tags" placeholder="添加标签" />
        </Form.Item>
      </Form>
    </Modal>
  );
};
```

---

### 3. 记忆详情对话框

```tsx
const MemoryDetailModal: React.FC<{
  visible: boolean;
  memory: MemoryDetails | null;
  onClose: () => void;
}> = ({ visible, memory, onClose }) => {
  if (!memory) return null;
  
  return (
    <Modal
      title="记忆详情"
      open={visible}
      onCancel={onClose}
      footer={[
        <Button key="close" onClick={onClose}>
          关闭
        </Button>,
      ]}
      width={800}
    >
      <div className="memory-details">
        <section>
          <h3>内容</h3>
          <p>{memory.content}</p>
        </section>
        
        <section>
          <h3>元数据</h3>
          <Descriptions column={2}>
            <Descriptions.Item label="类型">
              <Tag>{memory.memory_type}</Tag>
            </Descriptions.Item>
            <Descriptions.Item label="重要性">
              {(memory.importance * 100).toFixed(0)}%
            </Descriptions.Item>
            <Descriptions.Item label="置信度">
              {(memory.confidence * 100).toFixed(0)}%
            </Descriptions.Item>
            <Descriptions.Item label="使用次数">
              {memory.stats.access_count}
            </Descriptions.Item>
            <Descriptions.Item label="最后使用">
              {memory.stats.last_accessed_at 
                ? new Date(memory.stats.last_accessed_at).toLocaleString()
                : '未使用'}
            </Descriptions.Item>
          </Descriptions>
        </section>
        
        {memory.source && (
          <section>
            <h3>来源</h3>
            {memory.source.kind === 'chat' ? (
              <div>
                <p>来自对话: {memory.source.session_id}</p>
                {memory.conversation_snippet && (
                  <div className="conversation-snippet">
                    <pre>{memory.conversation_snippet}</pre>
                  </div>
                )}
                <Button
                  type="link"
                  onClick={() => window.open(`/chat/${memory.source.session_id}`, '_blank')}
                >
                  查看完整对话 →
                </Button>
              </div>
            ) : (
              <p>手动添加</p>
            )}
          </section>
        )}
        
        {memory.related_memories && memory.related_memories.length > 0 && (
          <section>
            <h3>相关记忆</h3>
            <List
              dataSource={memory.related_memories}
              renderItem={item => (
                <List.Item>
                  <List.Item.Meta
                    title={item.content}
                    description={`相似度: ${(item.similarity * 100).toFixed(0)}%`}
                  />
                </List.Item>
              )}
            />
          </section>
        )}
        
        {memory.activations && memory.activations.length > 0 && (
          <section>
            <h3>激活历史</h3>
            <Timeline>
              {memory.activations.map(activation => (
                <Timeline.Item key={activation.id}>
                  <p>
                    {new Date(activation.created_at).toLocaleString()}
                    {' - '}
                    <Link to={`/chat/${activation.session_id}`}>
                      查看对话
                    </Link>
                  </p>
                  <p className="activation-query">查询: {activation.query}</p>
                  <p className="activation-similarity">
                    相似度: {(activation.similarity * 100).toFixed(0)}%
                  </p>
                </Timeline.Item>
              ))}
            </Timeline>
          </section>
        )}
      </div>
    </Modal>
  );
};
```

---

## 总结

### 核心设计要点

1. **完整生命周期**：创建 → 使用 → 编辑 → 删除
2. **可追溯性**：记录来源和激活历史
3. **智能管理**：重要性、相似度、访问统计
4. **用户友好**：直观的 UI，快速搜索和筛选
5. **数据安全**：软删除机制，防止误删

### 预期效果

- **透明可控**：用户完全了解 AI 记住了什么
- **主动管理**：用户可以修正或删除错误记忆
- **性能优化**：通过访问统计优化召回
- **用户信任**：提升对 AI 系统的信任度

### 后续优化

1. **自动去重**：合并相似记忆
2. **记忆推荐**：主动建议用户添加记忆
3. **记忆图谱**：可视化记忆之间的关联
4. **批量操作**：批量编辑标签、重要性
5. **导出导入**：导出记忆备份，跨设备同步
