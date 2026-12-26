# 摘要层召回功能设计：可选开关方案

## 设计目标

参考 RAGFlow 的做法，将摘要层召回做成**知识库级别的可选开关**：
- ✅ 默认关闭（成本为 0）
- ✅ 用户自主选择是否开启
- ✅ 支持三种模式：关闭、文档级摘要、RAPTOR 递归摘要

---

## 1. 数据库 Schema 设计

### 1.1 知识库配置扩展

在 `knowledge_bases` 表添加摘要配置：

```sql
ALTER TABLE knowledge_bases ADD COLUMN summary_enabled BOOLEAN DEFAULT FALSE;
ALTER TABLE knowledge_bases ADD COLUMN summary_mode VARCHAR(16) DEFAULT 'document'; -- 'document' 或 'raptor'
ALTER TABLE knowledge_bases ADD COLUMN summary_max_clusters INT DEFAULT 64; -- RAPTOR 最大聚类数
```

对应的 Go 模型：

```go
// KnowledgeBase 知识库配置
type KnowledgeBase struct {
    ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
    OwnerID     string    `gorm:"type:varchar(64);index;not null" json:"owner_id"`
    Name        string    `gorm:"type:varchar(128);not null" json:"name"`
    Description string    `gorm:"type:varchar(512);default:''" json:"description"`
    Visibility  string    `gorm:"type:varchar(16);default:'private';index" json:"visibility"`
    Enabled     bool      `gorm:"default:true;index" json:"enabled"`
    DomainType  string    `gorm:"type:varchar(32);default:'general';index" json:"domain_type"`
    
    // 摘要层召回配置
    SummaryEnabled    bool   `gorm:"default:false" json:"summary_enabled"`     // 是否启用摘要层
    SummaryMode       string `gorm:"type:varchar(16);default:'document'" json:"summary_mode"` // document/raptor
    SummaryMaxClusters int   `gorm:"default:64" json:"summary_max_clusters"`  // RAPTOR 最大聚类数
    
    CreatedAt   time.Time `gorm:"not null" json:"created_at"`
    UpdatedAt   time.Time `gorm:"not null" json:"updated_at"`
}
```

### 1.2 摘要存储表

新增 `knowledge_summaries` 表存储生成的摘要：

```sql
CREATE TABLE knowledge_summaries (
    id BIGSERIAL PRIMARY KEY,
    knowledge_base_id BIGINT NOT NULL,
    document_id BIGINT NOT NULL,
    summary_type VARCHAR(16) NOT NULL, -- 'document', 'section', 'cluster'
    summary_level INT NOT NULL DEFAULT 1, -- 层级：1=文档级, 2=第一层聚类, 3=第二层...
    parent_summary_id BIGINT, -- 父摘要ID（RAPTOR树结构）
    content TEXT NOT NULL,
    section VARCHAR(512) DEFAULT '',
    chunk_indexes TEXT DEFAULT '', -- JSON数组：这个摘要覆盖的分块索引
    embedding_model VARCHAR(128),
    embedding VECTOR, -- pgvector 向量
    search_tokens TEXT DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    INDEX idx_kb_doc (knowledge_base_id, document_id),
    INDEX idx_embedding_model (embedding_model),
    FOREIGN KEY (knowledge_base_id) REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    FOREIGN KEY (document_id) REFERENCES knowledge_documents(id) ON DELETE CASCADE
);
```

对应的 Go 模型：

```go
// KnowledgeSummary 文档/聚类摘要，表名 knowledge_summaries
type KnowledgeSummary struct {
    ID                int64           `gorm:"primaryKey;autoIncrement" json:"id"`
    KnowledgeBaseID   int64           `gorm:"index;not null" json:"knowledge_base_id"`
    DocumentID        int64           `gorm:"index;not null" json:"document_id"`
    SummaryType       string          `gorm:"type:varchar(16);not null" json:"summary_type"` // document/section/cluster
    SummaryLevel      int             `gorm:"default:1;not null" json:"summary_level"`       // 层级
    ParentSummaryID   *int64          `json:"parent_summary_id"`                             // 父摘要（RAPTOR树）
    Content           string          `gorm:"type:text;not null" json:"content"`
    Section           string          `gorm:"type:varchar(512);default:''" json:"section"`
    ChunkIndexes      string          `gorm:"type:text;default:''" json:"chunk_indexes"`     // JSON: [1,2,3]
    EmbeddingModel    string          `gorm:"type:varchar(128)" json:"embedding_model"`
    Embedding         pgvector.Vector `gorm:"type:vector" json:"-"`
    SearchTokens      string          `gorm:"type:text;default:''" json:"search_tokens"`
    CreatedAt         time.Time       `gorm:"not null" json:"created_at"`
}

func (KnowledgeSummary) TableName() string { return "knowledge_summaries" }
```

---

## 2. 配置接口设计

### 2.1 前端配置界面

```typescript
// 知识库配置
interface KnowledgeBaseConfig {
  summary_enabled: boolean;      // 是否启用摘要层
  summary_mode: 'document' | 'raptor'; // 摘要模式
  summary_max_clusters?: number; // RAPTOR 最大聚类数（仅 raptor 模式）
}

// 配置表单
<Form>
  <Switch 
    label="启用摘要层召回" 
    checked={config.summary_enabled}
    onChange={(val) => setConfig({...config, summary_enabled: val})}
  />
  
  {config.summary_enabled && (
    <>
      <RadioGroup 
        label="摘要模式"
        value={config.summary_mode}
        onChange={(val) => setConfig({...config, summary_mode: val})}
      >
        <Radio value="document">
          文档级摘要（推荐）
          <small>成本低，每篇文档 1 次 LLM 调用</small>
        </Radio>
        <Radio value="raptor">
          RAPTOR 递归摘要（高级）
          <small>成本高，多次递归调用 LLM</small>
        </Radio>
      </RadioGroup>
      
      {config.summary_mode === 'raptor' && (
        <NumberInput
          label="最大聚类数"
          value={config.summary_max_clusters}
          min={8}
          max={1024}
          default={64}
        />
      )}
      
      <Alert type="warning">
        ⚠️ 启用摘要层会增加入库成本：
        - 文档级摘要：约 500 tokens/文档
        - RAPTOR 摘要：约 3000 tokens/文档
      </Alert>
    </>
  )}
</Form>
```

### 2.2 后端 API

```go
// PUT /api/v1/knowledge-bases/:id/summary-config
// UpdateKnowledgeBaseSummaryConfig 更新摘要配置
// @Summary 配置知识库摘要层召回
// @Tags knowledge-base
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param id path int true "知识库ID"
// @Param config body dto.SummaryConfig true "摘要配置"
// @Success 200 {object} response.Response
// @Router /api/v1/knowledge-bases/{id}/summary-config [put]
func (h *KnowledgeHandler) UpdateKnowledgeBaseSummaryConfig(c *gin.Context) {
    var req dto.SummaryConfig
    if err := c.ShouldBindJSON(&req); err != nil {
        response.BadRequest(c, "参数错误")
        return
    }
    
    kbID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
    userID := c.GetString("user_id")
    
    // 权限检查：只有所有者可以修改配置
    kb, err := h.store.GetKnowledgeBase(kbID)
    if err != nil || kb.OwnerID != userID {
        response.Forbidden(c, "无权限修改此知识库")
        return
    }
    
    // 更新配置
    err = h.store.UpdateKnowledgeBaseSummaryConfig(kbID, &req)
    if err != nil {
        response.InternalError(c, "更新配置失败")
        return
    }
    
    // 如果从关闭变为启用，提示需要重新索引
    if req.Enabled && !kb.SummaryEnabled {
        response.Success(c, map[string]interface{}{
            "message": "配置已更新，请重新索引文档以生成摘要",
            "need_reindex": true,
        })
        return
    }
    
    response.Success(c, nil)
}
```

---

## 3. 入库流程改造

### 3.1 文档级摘要（简单模式）

```go
// pkg/knowledge/ingest/summary.go

// GenerateDocumentSummary 为文档生成摘要（文档级模式）
func GenerateDocumentSummary(ctx context.Context, doc *models.KnowledgeDocument, llmClient *llm.Client) (*models.KnowledgeSummary, error) {
    // 1. 检查是否启用摘要
    kb, err := store.GetKnowledgeBase(doc.KnowledgeBaseID)
    if err != nil || !kb.SummaryEnabled {
        return nil, nil // 未启用，跳过
    }
    
    if kb.SummaryMode != "document" {
        return nil, nil // 不是文档级模式
    }
    
    // 2. 调用 LLM 生成摘要
    prompt := fmt.Sprintf(`请为以下文档生成一个简洁的摘要（200字以内），概括文档的主要内容：

标题：%s

内容：
%s

摘要：`, doc.Title, truncate(doc.CleanedText, 8000))
    
    summaryText, err := llmClient.Complete(ctx, prompt)
    if err != nil {
        return nil, fmt.Errorf("生成摘要失败: %w", err)
    }
    
    // 3. 生成摘要的向量
    embedding, err := embClient.Embed(ctx, summaryText)
    if err != nil {
        return nil, fmt.Errorf("向量化摘要失败: %w", err)
    }
    
    // 4. 构建摘要对象
    summary := &models.KnowledgeSummary{
        KnowledgeBaseID: doc.KnowledgeBaseID,
        DocumentID:      doc.ID,
        SummaryType:     "document",
        SummaryLevel:    1,
        Content:         summaryText,
        Section:         "[文档摘要]",
        ChunkIndexes:    "[]", // 文档级摘要覆盖所有分块
        EmbeddingModel:  embClient.Model(),
        Embedding:       pgvector.NewVector(embedding),
        SearchTokens:    tokenize.BuildSearchTokens(doc.Title, "[文档摘要]", summaryText),
    }
    
    return summary, nil
}
```

### 3.2 RAPTOR 递归摘要（高级模式）

```go
// pkg/knowledge/ingest/raptor.go

// BuildRAPTORTree 构建 RAPTOR 摘要树
func BuildRAPTORTree(ctx context.Context, doc *models.KnowledgeDocument, chunks []store.NewKnowledgeChunk, kb *models.KnowledgeBase, llmClient *llm.Client, embClient *llm.EmbeddingClient) ([]*models.KnowledgeSummary, error) {
    if kb.SummaryMode != "raptor" {
        return nil, nil
    }
    
    var allSummaries []*models.KnowledgeSummary
    currentLevel := chunks // 第 0 层：原始分块
    level := 1
    
    for len(currentLevel) > 1 && level <= 5 { // 最多 5 层
        // 1. 对当前层聚类
        clusters := clusterByEmbedding(currentLevel, kb.SummaryMaxClusters)
        
        // 2. 为每个聚类生成摘要
        var nextLevel []store.NewKnowledgeChunk
        for i, cluster := range clusters {
            // 合并聚类中的内容
            combinedText := joinClusterTexts(cluster)
            
            // 调用 LLM 生成摘要
            prompt := fmt.Sprintf(`请为以下内容生成一个简洁的摘要：

%s

摘要：`, combinedText)
            
            summaryText, err := llmClient.Complete(ctx, prompt)
            if err != nil {
                return nil, fmt.Errorf("生成聚类摘要失败: %w", err)
            }
            
            // 生成向量
            embedding, err := embClient.Embed(ctx, summaryText)
            if err != nil {
                return nil, fmt.Errorf("向量化摘要失败: %w", err)
            }
            
            // 保存摘要
            summary := &models.KnowledgeSummary{
                KnowledgeBaseID: doc.KnowledgeBaseID,
                DocumentID:      doc.ID,
                SummaryType:     "cluster",
                SummaryLevel:    level,
                Content:         summaryText,
                Section:         fmt.Sprintf("[L%d-聚类%d]", level, i),
                ChunkIndexes:    serializeChunkIndexes(cluster),
                EmbeddingModel:  embClient.Model(),
                Embedding:       pgvector.NewVector(embedding),
                SearchTokens:    tokenize.BuildSearchTokens(doc.Title, "", summaryText),
            }
            allSummaries = append(allSummaries, summary)
            
            // 下一层输入
            nextLevel = append(nextLevel, store.NewKnowledgeChunk{
                Content:   summaryText,
                Embedding: pgvector.NewVector(embedding),
            })
        }
        
        currentLevel = nextLevel
        level++
    }
    
    return allSummaries, nil
}

// clusterByEmbedding 按向量相似度聚类
func clusterByEmbedding(chunks []store.NewKnowledgeChunk, maxClusters int) [][]store.NewKnowledgeChunk {
    // 使用 k-means 或层次聚类算法
    // 这里简化实现
    // TODO: 实现聚类算法
    return nil
}
```

### 3.3 集成到入库流程

```go
// internal/services/knowledge_service.go

func (s *KnowledgeService) IngestDocument(ctx context.Context, docID int64) error {
    // 1. 获取文档
    doc, err := s.store.GetKnowledgeDocument(docID)
    if err != nil {
        return err
    }
    
    // 2. 解析和切分
    chunks, err := ingest.ProcessDocument(doc)
    if err != nil {
        return err
    }
    
    // 3. 向量化
    embeddings, err := s.embClient.BatchEmbed(ctx, extractTexts(chunks))
    if err != nil {
        return err
    }
    
    // 4. 保存分块
    err = s.store.ReplaceKnowledgeDocument(doc, chunks, nil)
    if err != nil {
        return err
    }
    
    // 5. 生成摘要（如果启用）
    kb, _ := s.store.GetKnowledgeBase(doc.KnowledgeBaseID)
    if kb != nil && kb.SummaryEnabled {
        var summaries []*models.KnowledgeSummary
        
        switch kb.SummaryMode {
        case "document":
            // 文档级摘要
            summary, err := ingest.GenerateDocumentSummary(ctx, doc, s.llmClient)
            if err != nil {
                log.Printf("生成文档摘要失败: %v", err)
            } else if summary != nil {
                summaries = append(summaries, summary)
            }
            
        case "raptor":
            // RAPTOR 递归摘要
            summaries, err = ingest.BuildRAPTORTree(ctx, doc, chunks, kb, s.llmClient, s.embClient)
            if err != nil {
                log.Printf("生成 RAPTOR 摘要失败: %v", err)
            }
        }
        
        // 保存摘要
        if len(summaries) > 0 {
            err = s.store.SaveKnowledgeSummaries(summaries)
            if err != nil {
                log.Printf("保存摘要失败: %v", err)
            }
        }
    }
    
    return nil
}
```

---

## 4. 检索集成

### 4.1 摘要召回通道

```go
// internal/store/knowledge_search.go

// SearchSummaryChunks 摘要层召回
func (s *Store) SearchSummaryChunks(queryEmbedding pgvector.Vector, embeddingModel, userID string, knowledgeBaseIDs []int64, candidateK int, minSimilarity float64) []KnowledgeChunkRecord {
    knowledgeBaseIDs = s.resolveSearchScope(userID, knowledgeBaseIDs)
    if len(knowledgeBaseIDs) == 0 || candidateK <= 0 {
        return nil
    }
    
    var rows []struct {
        models.KnowledgeSummary
        DocumentPath      string
        Title             string
        KnowledgeBaseName string
    }
    
    err := s.db.Raw(`
        SELECT s.*, d.path AS document_path, d.title, kb.name AS knowledge_base_name
        FROM knowledge_summaries s
        JOIN knowledge_documents d ON d.id = s.document_id
        JOIN knowledge_bases kb ON kb.id = s.knowledge_base_id
        WHERE s.embedding_model = ?
          AND d.status = 'ready'
          AND kb.enabled = true
          AND kb.summary_enabled = true
          AND s.knowledge_base_id IN ?
          AND (kb.owner_id = ? OR kb.visibility = 'public')
        ORDER BY (s.embedding <=> ?) ASC, s.id ASC
        LIMIT ?`,
        embeddingModel, knowledgeBaseIDs, userID, queryEmbedding, candidateK,
    ).Scan(&rows).Error
    
    if err != nil {
        return nil
    }
    
    var out []KnowledgeChunkRecord
    for _, r := range rows {
        sim := 1.0 - cosineDistance(queryEmbedding.Slice(), r.Embedding.Slice())
        if sim >= minSimilarity {
            out = append(out, KnowledgeChunkRecord{
                Content:           r.Content,
                DocumentPath:      r.DocumentPath,
                Title:             r.Title,
                Section:           r.Section,
                ChunkIndex:        -1, // 摘要的特殊标记
                Similarity:        sim,
                ChunkID:           r.ID,
                DocumentID:        r.DocumentID,
                KnowledgeBaseID:   r.KnowledgeBaseID,
                KnowledgeBaseName: r.KnowledgeBaseName,
                MatchType:         "summary",
            })
        }
    }
    
    return out
}
```

### 4.2 四路召回融合

```go
// internal/store/knowledge_search.go

// HybridSearchKnowledgeChunks 融合向量、关键词、图谱、摘要四路召回
func (s *Store) HybridSearchKnowledgeChunks(queryEmbedding pgvector.Vector, queryText, embeddingModel, userID string, knowledgeBaseIDs []int64, opts HybridOptions) HybridSearchResult {
    // 1. 向量召回
    vectorRows, _ := s.SearchKnowledgeChunks(queryEmbedding, embeddingModel, userID, knowledgeBaseIDs, opts.CandidateK, opts.CandidateK, opts.MinSimilarity, opts.MetadataFilter)
    
    // 2. 关键词召回
    var keywordRows []KnowledgeChunkRecord
    if opts.HybridEnabled {
        keywordRows = s.SearchKeywordChunks(queryText, embeddingModel, userID, queryEmbedding, knowledgeBaseIDs, opts.KeywordCandidateK, opts.KeywordMinCoverage, opts.MetadataFilter)
    }
    
    // 3. 图谱召回
    var graphRows []KnowledgeChunkRecord
    if opts.GraphEnabled {
        graphRows = s.SearchGraphChunks(queryText, embeddingModel, userID, queryEmbedding, knowledgeBaseIDs, opts.GraphCandidateK, opts.GraphMinCoverage, opts.MetadataFilter)
    }
    
    // 4. 摘要召回（新增）
    var summaryRows []KnowledgeChunkRecord
    if opts.SummaryEnabled {
        summaryRows = s.SearchSummaryChunks(queryEmbedding, embeddingModel, userID, knowledgeBaseIDs, opts.SummaryCandidateK, opts.MinSimilarity)
    }
    
    // 5. RRF 融合
    channelRows := map[string][]KnowledgeChunkRecord{
        "vector":  vectorRows,
        "keyword": keywordRows,
        "graph":   graphRows,
        "summary": summaryRows,
    }
    
    var rankings [][]int64
    for _, name := range []string{"vector", "keyword", "graph", "summary"} {
        rows := channelRows[name]
        if len(rows) == 0 {
            continue
        }
        ids := make([]int64, len(rows))
        for i, r := range rows {
            ids[i] = r.ChunkID
        }
        rankings = append(rankings, ids)
    }
    
    fused := FuseRankings(rankings, opts.RRFK)
    
    // ... 后续融合和排序逻辑
    
    return HybridSearchResult{
        Rows:          ordered,
        ChannelCounts: RecallChannelStats{
            Vector:  len(vectorRows),
            Keyword: len(keywordRows),
            Graph:   len(graphRows),
            Summary: len(summaryRows), // 新增
        },
        FusedCount: len(merged),
    }
}
```

---

## 5. 成本追踪

### 5.1 记录 LLM 调用成本

```go
// internal/store/knowledge.go

// KnowledgeIngestStats 入库统计
type KnowledgeIngestStats struct {
    DocumentID      int64   `json:"document_id"`
    ChunkCount      int     `json:"chunk_count"`
    SummaryCount    int     `json:"summary_count"`
    SummaryTokens   int     `json:"summary_tokens"`   // 生成摘要消耗的 tokens
    SummaryCostUSD  float64 `json:"summary_cost_usd"` // 摘要成本（美元）
    TotalCostUSD    float64 `json:"total_cost_usd"`
}

// 在入库时记录
func (s *KnowledgeService) IngestDocument(ctx context.Context, docID int64) (*KnowledgeIngestStats, error) {
    stats := &KnowledgeIngestStats{DocumentID: docID}
    
    // ... 切分和向量化
    
    // 生成摘要并记录成本
    if kb.SummaryEnabled {
        startTokens := s.llmClient.TokenCount()
        
        summaries, err := ingest.GenerateDocumentSummary(ctx, doc, s.llmClient)
        
        endTokens := s.llmClient.TokenCount()
        summaryTokens := endTokens - startTokens
        
        stats.SummaryCount = len(summaries)
        stats.SummaryTokens = summaryTokens
        stats.SummaryCostUSD = calculateCost(summaryTokens, s.llmClient.Model())
    }
    
    return stats, nil
}
```

### 5.2 前端展示成本

```typescript
// 入库结果展示
<Alert type="info">
  ✅ 文档入库成功
  
  <ul>
    <li>分块数量：{stats.chunk_count}</li>
    <li>摘要数量：{stats.summary_count}</li>
    {stats.summary_enabled && (
      <>
        <li>摘要 Tokens：{stats.summary_tokens}</li>
        <li>摘要成本：${stats.summary_cost_usd.toFixed(4)}</li>
      </>
    )}
  </ul>
</Alert>
```

---

## 6. 迁移脚本

### 6.1 数据库迁移

```sql
-- migrations/20240101_add_summary_support.sql

-- 1. 添加知识库摘要配置字段
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS summary_enabled BOOLEAN DEFAULT FALSE;
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS summary_mode VARCHAR(16) DEFAULT 'document';
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS summary_max_clusters INT DEFAULT 64;

-- 2. 创建摘要表
CREATE TABLE IF NOT EXISTS knowledge_summaries (
    id BIGSERIAL PRIMARY KEY,
    knowledge_base_id BIGINT NOT NULL,
    document_id BIGINT NOT NULL,
    summary_type VARCHAR(16) NOT NULL,
    summary_level INT NOT NULL DEFAULT 1,
    parent_summary_id BIGINT,
    content TEXT NOT NULL,
    section VARCHAR(512) DEFAULT '',
    chunk_indexes TEXT DEFAULT '',
    embedding_model VARCHAR(128),
    embedding VECTOR,
    search_tokens TEXT DEFAULT '',
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    
    CONSTRAINT fk_kb FOREIGN KEY (knowledge_base_id) REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    CONSTRAINT fk_doc FOREIGN KEY (document_id) REFERENCES knowledge_documents(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_summaries_kb_doc ON knowledge_summaries(knowledge_base_id, document_id);
CREATE INDEX IF NOT EXISTS idx_summaries_embedding_model ON knowledge_summaries(embedding_model);
CREATE INDEX IF NOT EXISTS idx_summaries_type_level ON knowledge_summaries(summary_type, summary_level);
```

### 6.2 为现有文档生成摘要

```go
// cmd/tools/generate_summaries.go

// 为已启用摘要的知识库补充生成摘要
func main() {
    // 1. 查找已启用摘要的知识库
    var kbs []models.KnowledgeBase
    db.Where("summary_enabled = ?", true).Find(&kbs)
    
    for _, kb := range kbs {
        log.Printf("处理知识库: %s", kb.Name)
        
        // 2. 获取该库的所有文档
        var docs []models.KnowledgeDocument
        db.Where("knowledge_base_id = ? AND status = 'ready'", kb.ID).Find(&docs)
        
        // 3. 为每篇文档生成摘要
        for _, doc := range docs {
            // 检查是否已有摘要
            var count int64
            db.Model(&models.KnowledgeSummary{}).
                Where("document_id = ?", doc.ID).
                Count(&count)
            
            if count > 0 {
                log.Printf("  文档 %s 已有摘要，跳过", doc.Title)
                continue
            }
            
            // 生成摘要
            summary, err := ingest.GenerateDocumentSummary(ctx, &doc, llmClient)
            if err != nil {
                log.Printf("  生成摘要失败: %v", err)
                continue
            }
            
            // 保存
            db.Create(summary)
            log.Printf("  ✅ 文档 %s 摘要已生成", doc.Title)
        }
    }
}
```

---

## 7. 监控和调试

### 7.1 检索诊断信息

```go
// pkg/knowledge/retrieve/types.go

type PipelineStats struct {
    VectorCandidates  int `json:"vector_candidates"`
    KeywordCandidates int `json:"keyword_candidates"`
    GraphCandidates   int `json:"graph_candidates"`
    SummaryCandidates int `json:"summary_candidates"` // 新增
    FusedCandidates   int `json:"fused_candidates"`
    // ...
}

type SearchTrace struct {
    // ...
    Channels map[string]SearchTraceChannel `json:"channels"`
    // channels["summary"] 会包含摘要召回的诊断信息
}
```

### 7.2 前端诊断面板

```typescript
// 检索诊断
<DebugPanel>
  <h3>召回通道统计</h3>
  <ul>
    <li>向量召回：{stats.vector_candidates} 条</li>
    <li>关键词召回：{stats.keyword_candidates} 条</li>
    <li>图谱召回：{stats.graph_candidates} 条</li>
    <li>摘要召回：{stats.summary_candidates} 条</li>
    <li>融合后：{stats.fused_candidates} 条</li>
  </ul>
  
  {trace.channels.summary && (
    <>
      <h4>摘要召回详情</h4>
      {trace.channels.summary.candidates.map(c => (
        <div key={c.chunk_id}>
          <Badge>{c.match_type}</Badge>
          <span>{c.section}</span>
          <span>相似度: {c.similarity.toFixed(3)}</span>
        </div>
      ))}
    </>
  )}
</DebugPanel>
```

---

## 8. 文档和示例

### 8.1 用户文档

```markdown
# 摘要层召回功能说明

## 功能介绍

摘要层召回能够让知识库回答"整体性问题"，例如：
- "这份手册主要讲什么？"
- "这批文档涉及哪些主题？"

## 配置步骤

1. 进入知识库设置
2. 启用"摘要层召回"开关
3. 选择摘要模式：
   - **文档级摘要**（推荐）：成本低，每篇文档 1 次 LLM 调用
   - **RAPTOR 递归摘要**：成本高，支持更复杂的多跳问答
4. 点击"保存配置"
5. **重新索引文档**以生成摘要

## 成本说明

| 模式 | 每篇文档成本 | 1000 篇成本 | 适用场景 |
|------|-------------|------------|---------|
| 关闭 | 0 | 0 | 常规问答 |
| 文档级摘要 | ~500 tokens | 50 万 tokens | 文档概览 |
| RAPTOR 递归 | ~3000 tokens | 300 万 tokens | 深度分析 |

## 注意事项

⚠️ 启用后需要重新索引文档
⚠️ 文档更新时会重新生成摘要
⚠️ 建议先用文档级摘要测试效果
```

---

## 9. 实现优先级

### 阶段 1：数据库和基础设施（1-2天）
- [ ] 添加 `knowledge_summaries` 表
- [ ] 扩展 `knowledge_bases` 配置字段
- [ ] 实现 Store 层基础方法

### 阶段 2：文档级摘要（2-3天）
- [ ] 实现文档摘要生成逻辑
- [ ] 集成到入库流程
- [ ] 添加摘要召回通道
- [ ] 配置接口和前端界面

### 阶段 3：RAPTOR 递归摘要（3-5天）
- [ ] 实现聚类算法
- [ ] 实现递归摘要生成
- [ ] 树结构存储和检索
- [ ] 成本追踪和监控

### 阶段 4：优化和监控（1-2天）
- [ ] 检索诊断面板
- [ ] 成本统计展示
- [ ] 迁移脚本和文档

---

## 10. 总结

这个设计方案的核心优势：

✅ **用户可控**：知识库级别开关，默认关闭
✅ **成本透明**：前端展示成本估算，让用户知情决策
✅ **阶梯实现**：先做简单的文档级摘要，再考虑 RAPTOR
✅ **不影响现有功能**：作为额外召回通道，不替代现有三路召回
✅ **易于扩展**：预留了 RAPTOR 和更多摘要模式的接口

参考了 RAGFlow 的做法，但更加务实和渐进 👍
