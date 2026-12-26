package store

import (
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// KnowledgeStoreMixin 文档与片段读写；管理操作限定知识库，检索额外限定可见性。
type KnowledgeStoreMixin struct{}

// KnowledgeDocumentStatus 文档处理状态。
const (
	DocStatusQueued     = "queued"
	DocStatusProcessing = "processing"
	DocStatusReady      = "ready"
	DocStatusFailed     = "failed"
)

// KnowledgeChunkRecord 带文档来源和相似度的知识片段。
type KnowledgeChunkRecord struct {
	Content           string   `json:"content"`
	DocumentPath      string   `json:"document_path"`
	Title             string   `json:"title"`
	Section           string   `json:"section"`
	ChunkIndex        int      `json:"chunk_index"`
	Similarity        float64  `json:"similarity"`
	ChunkID           int64    `json:"chunk_id"`
	DocumentID        int64    `json:"document_id"`
	KnowledgeBaseID   int64    `json:"knowledge_base_id"`
	KnowledgeBaseName string   `json:"knowledge_base_name"`
	DomainType        string   `json:"domain_type"`
	GameVersion       string   `json:"game_version"`
	GamePlatform      string   `json:"game_platform"`
	PublishedAt       *string  `json:"published_at"`
	MedicalSource     string   `json:"medical_source"`
	MedicalReviewer   string   `json:"medical_reviewer"`
	MedicalReviewedAt *string  `json:"medical_reviewed_at"`
	RRFScore          float64  `json:"rrf_score"`
	RerankScore       *float64 `json:"rerank_score"`
	MatchType         string   `json:"match_type"`
	GraphScore        float64  `json:"graph_score"`
	CoverageScore     float64  `json:"coverage_score,omitempty"`
	RecallChannels    []string `json:"recall_channels"`
}

// NewKnowledgeChunk 待写入的切分片段及其向量。
type NewKnowledgeChunk struct {
	ChunkIndex   int
	Content      string
	Section      string
	Embedding    pgvector.Vector
	SearchTokens string
}

// GraphRelation 待写入的图谱边。
type GraphRelation struct {
	ChunkIndex int
	Source     string
	Target     string
	Relation   string
}

// GetKnowledgeDocumentByPath 按知识库内稳定路径读取文档版本。
func (s *Store) GetKnowledgeDocumentByPath(path string, knowledgeBaseID *int64) (*models.KnowledgeDocument, error) {
	q := s.db.Where("path = ?", path)
	if knowledgeBaseID != nil {
		q = q.Where("knowledge_base_id = ?", *knowledgeBaseID)
	}
	var row models.KnowledgeDocument
	err := q.First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// ListKnowledgeDocuments 列出指定库资料。
func (s *Store) ListKnowledgeDocuments(knowledgeBaseID *int64, userID *string, ownedOnly bool) ([]models.KnowledgeDocument, error) {
	q := s.db
	if knowledgeBaseID != nil {
		q = q.Where("knowledge_documents.knowledge_base_id = ?", *knowledgeBaseID)
	}
	if userID != nil {
		q = q.Joins("JOIN knowledge_bases ON knowledge_bases.id = knowledge_documents.knowledge_base_id")
		if ownedOnly {
			q = q.Where("knowledge_bases.owner_id = ?", *userID)
		} else {
			q = q.Where("knowledge_bases.owner_id = ? OR knowledge_bases.visibility = 'public'", *userID)
		}
	}
	var rows []models.KnowledgeDocument
	err := q.Order("knowledge_documents.updated_at DESC, knowledge_documents.id DESC").Find(&rows).Error
	return rows, err
}

// GetKnowledgeDocument 按 ID 查询文档。
func (s *Store) GetKnowledgeDocument(documentID int64) (*models.KnowledgeDocument, error) {
	var row models.KnowledgeDocument
	err := s.db.Where("id = ?", documentID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpsertKnowledgeDocument 保存待索引的新文档或新原稿。
func (s *Store) UpsertKnowledgeDocument(doc *models.KnowledgeDocument) (int64, error) {
	var row models.KnowledgeDocument
	err := s.db.Where("path = ? AND knowledge_base_id = ?", doc.Path, doc.KnowledgeBaseID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		if err := s.db.Create(doc).Error; err != nil {
			return 0, err
		}
		return doc.ID, nil
	} else if err != nil {
		return 0, err
	}
	// 更新现有文档为待索引状态。
	updates := map[string]interface{}{
		"title":           doc.Title,
		"source_format":   doc.SourceFormat,
		"status":          DocStatusQueued,
		"content_hash":    doc.ContentHash,
		"embedding_model": doc.EmbeddingModel,
		"raw_text":        doc.RawText,
		"cleaned_text":    doc.CleanedText,
		"error_message":   "",
		"updated_at":      now(),
	}
	if doc.SourceContent != nil {
		updates["source_content"] = doc.SourceContent
	}
	if err := s.db.Model(&row).Updates(updates).Error; err != nil {
		return 0, err
	}
	return row.ID, nil
}

// SetKnowledgeDocumentStatus 更新文档状态。
func (s *Store) SetKnowledgeDocumentStatus(documentID int64, status, errorMessage string) error {
	if len(errorMessage) > 4000 {
		errorMessage = errorMessage[:4000]
	}
	return s.db.Model(&models.KnowledgeDocument{}).Where("id = ?", documentID).
		Updates(map[string]interface{}{"status": status, "error_message": errorMessage, "updated_at": now()}).Error
}

// UpdateKnowledgeDocumentContent 保存校对稿并重新排队。
func (s *Store) UpdateKnowledgeDocumentContent(documentID int64, title, cleanedText string, values map[string]interface{}) (bool, error) {
	values["title"] = title
	values["cleaned_text"] = cleanedText
	values["status"] = DocStatusQueued
	values["error_message"] = ""
	values["updated_at"] = now()
	result := s.db.Model(&models.KnowledgeDocument{}).Where("id = ?", documentID).Updates(values)
	return result.RowsAffected == 1, result.Error
}

// UpdateKnowledgeDocumentMetadata 仅更新版本/审核等来源元数据。
func (s *Store) UpdateKnowledgeDocumentMetadata(documentID int64, values map[string]interface{}) (bool, error) {
	allowed := map[string]bool{
		"game_version": true, "game_platform": true, "published_at": true,
		"medical_source": true, "medical_reviewer": true, "medical_reviewed_at": true,
	}
	filtered := map[string]interface{}{"updated_at": now()}
	for k, v := range values {
		if allowed[k] {
			filtered[k] = v
		}
	}
	result := s.db.Model(&models.KnowledgeDocument{}).Where("id = ?", documentID).Updates(filtered)
	return result.RowsAffected == 1, result.Error
}

// ListKnowledgeChunks 按文档内顺序返回已索引片段。
func (s *Store) ListKnowledgeChunks(documentID int64) ([]models.KnowledgeChunk, error) {
	var rows []models.KnowledgeChunk
	err := s.db.Where("document_id = ?", documentID).Order("chunk_index ASC").Find(&rows).Error
	return rows, err
}

// KnowledgePiece 父子检索使用的文档内分块（不含向量）。
type KnowledgePiece struct {
	ChunkID    int64
	ChunkIndex int
	Section    string
	Content    string
}

// ListKnowledgePiecesByDocuments 一次性取出多篇文档的全部分块，按文档内顺序返回。
func (s *Store) ListKnowledgePiecesByDocuments(documentIDs []int64, embeddingModel string) (map[int64][]KnowledgePiece, error) {
	out := make(map[int64][]KnowledgePiece, len(documentIDs))
	if len(documentIDs) == 0 {
		return out, nil
	}
	var rows []models.KnowledgeChunk
	err := s.db.Select("id", "document_id", "chunk_index", "section", "content").
		Where("document_id IN ? AND embedding_model = ?", documentIDs, embeddingModel).
		Order("document_id ASC, chunk_index ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.DocumentID] = append(out[row.DocumentID], KnowledgePiece{
			ChunkID: row.ID, ChunkIndex: row.ChunkIndex, Section: row.Section, Content: row.Content,
		})
	}
	return out, nil
}

// ReplaceKnowledgeDocument 同事务替换文档全部片段、图谱边并标记就绪。
func (s *Store) ReplaceKnowledgeDocument(doc *models.KnowledgeDocument, chunks []NewKnowledgeChunk, relations []GraphRelation) (int64, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var row models.KnowledgeDocument
		err := tx.Where("path = ? AND knowledge_base_id = ?", doc.Path, doc.KnowledgeBaseID).First(&row).Error
		if err == gorm.ErrRecordNotFound {
			doc.Status = DocStatusReady
			doc.Revision = 1
			doc.ChunkCount = len(chunks)
			if err := tx.Create(doc).Error; err != nil {
				return err
			}
			row = *doc
		} else if err != nil {
			return err
		} else {
			if err := tx.Where("document_id = ?", row.ID).Delete(&models.KnowledgeGraphEdge{}).Error; err != nil {
				return err
			}
			if err := tx.Where("document_id = ?", row.ID).Delete(&models.KnowledgeChunk{}).Error; err != nil {
				return err
			}
			indexedAt := now()
			if err := tx.Model(&row).Updates(map[string]interface{}{
				"title": doc.Title, "content_hash": doc.ContentHash, "embedding_model": doc.EmbeddingModel,
				"revision": gorm.Expr("revision + 1"), "chunk_count": len(chunks),
				"status": DocStatusReady, "error_message": "", "indexed_at": indexedAt, "updated_at": now(),
			}).Error; err != nil {
				return err
			}
		}

		chunkIDs := make(map[int]int64, len(chunks))
		for _, c := range chunks {
			stored := models.KnowledgeChunk{
				DocumentID:     row.ID,
				ChunkIndex:     c.ChunkIndex,
				Content:        c.Content,
				Section:        c.Section,
				EmbeddingModel: doc.EmbeddingModel,
				SearchTokens:   c.SearchTokens,
				Embedding:      c.Embedding,
			}
			if err := tx.Create(&stored).Error; err != nil {
				return err
			}
			chunkIDs[c.ChunkIndex] = stored.ID
		}
		for _, rel := range relations {
			chunkID, ok := chunkIDs[rel.ChunkIndex]
			if !ok {
				continue
			}
			edge := models.KnowledgeGraphEdge{
				KnowledgeBaseID: row.KnowledgeBaseID,
				DocumentID:      row.ID,
				ChunkID:         chunkID,
				ChunkIndex:      rel.ChunkIndex,
				SourceEntity:    truncate(rel.Source, 128),
				TargetEntity:    truncate(rel.Target, 128),
				Relation:        truncate(rel.Relation, 64),
			}
			if err := tx.Create(&edge).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return doc.ID, nil
}

// DeleteKnowledgeDocumentByID 按 ID 删除文档及全部片段。
func (s *Store) DeleteKnowledgeDocumentByID(documentID int64) (bool, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("document_id = ?", documentID).Delete(&models.KnowledgeGraphEdge{}).Error; err != nil {
			return err
		}
		if err := tx.Where("document_id = ?", documentID).Delete(&models.KnowledgeChunk{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", documentID).Delete(&models.KnowledgeDocument{}).Error
	})
	if err != nil {
		return false, err
	}
	return true, nil
}

// RecoverStaleKnowledgeDocuments 把遗留 processing 标记为 failed。
func (s *Store) RecoverStaleKnowledgeDocuments() (int, error) {
	result := s.db.Model(&models.KnowledgeDocument{}).
		Where("status = ?", DocStatusProcessing).
		Updates(map[string]interface{}{"status": DocStatusFailed, "error_message": "服务重启中断了索引任务，请点击重新索引", "updated_at": now()})
	return int(result.RowsAffected), result.Error
}

// BackfillKnowledgeSearchTokens 为旧片段补预分词（占位；分词逻辑在 rag 层）。
func (s *Store) BackfillKnowledgeSearchTokens() (int, error) {
	// 占位实现：实际分词由 rag 层 tokenize 后逐条更新；此处仅返回 0。
	return 0, nil
}

// SearchKnowledgeChunks 向量检索指定可见、启用、绑定库的片段。
func (s *Store) SearchKnowledgeChunks(queryEmbedding pgvector.Vector, embeddingModel, userID string, knowledgeBaseIDs []int64, topK, candidateK int, minSimilarity float64, metadataFilter *MetadataFilter) ([]KnowledgeChunkRecord, error) {
	knowledgeBaseIDs = s.resolveSearchScope(userID, knowledgeBaseIDs)
	if len(knowledgeBaseIDs) == 0 || topK <= 0 || candidateK <= 0 {
		return nil, nil
	}
	limit := topK
	if candidateK > limit {
		limit = candidateK
	}
	type row struct {
		models.KnowledgeChunk
		DocumentPath      string
		Title             string
		KnowledgeBaseName string
		KnowledgeBaseID   int64
		DomainType        string
		GameVersion       string
		GamePlatform      string
		PublishedAt       *string
		MedicalSource     string
		MedicalReviewer   string
		MedicalReviewedAt *string
	}

	var rows []row
	baseSQL := `SELECT c.*, d.path AS document_path, d.title, kb.name AS knowledge_base_name,
		        d.knowledge_base_id, kb.domain_type, d.game_version, d.game_platform, d.published_at,
		        d.medical_source, d.medical_reviewer, d.medical_reviewed_at
		 FROM knowledge_chunks c
		 JOIN knowledge_documents d ON d.id = c.document_id
		 JOIN knowledge_bases kb ON kb.id = d.knowledge_base_id
		 WHERE c.embedding_model = ?
		   AND d.status = 'ready'
		   AND kb.enabled = true
		   AND d.knowledge_base_id IN ?
		   AND (kb.owner_id = ? OR kb.visibility = 'public')`
	args := []interface{}{embeddingModel, knowledgeBaseIDs, userID}

	// 应用元数据预过滤
	if metadataFilter != nil {
		filterSQL, filterArgs := buildMetadataFilterSQL(metadataFilter, "d")
		if filterSQL != "" {
			baseSQL += " AND " + filterSQL
			args = append(args, filterArgs...)
		}
	}

	if minSimilarity >= 0 {
		// 召回前阈值只作为宽松 guard；最终精度应优先交给 rerank 分数和选择器。
		args = append(args, queryEmbedding, 1.0-minSimilarity)
		baseSQL += ` AND (c.embedding <=> ?) <= ?`
	}
	args = append(args, queryEmbedding, limit)
	baseSQL += ` ORDER BY (c.embedding <=> ?) ASC, c.id ASC LIMIT ?`
	err := s.db.Raw(baseSQL, args...).Scan(&rows).Error
	if err != nil {
		return nil, err
	}

	out := make([]KnowledgeChunkRecord, 0, len(rows))
	for _, r := range rows {
		sim := 1.0 - cosineDistance(queryEmbedding.Slice(), r.Embedding.Slice())
		out = append(out, KnowledgeChunkRecord{
			Content: r.Content, DocumentPath: r.DocumentPath, Title: r.Title,
			Section: r.Section, ChunkIndex: r.ChunkIndex, Similarity: sim,
			ChunkID: r.ID, DocumentID: r.DocumentID, KnowledgeBaseID: r.KnowledgeBaseID,
			KnowledgeBaseName: r.KnowledgeBaseName, DomainType: r.DomainType,
			GameVersion: r.GameVersion, GamePlatform: r.GamePlatform, PublishedAt: r.PublishedAt,
			MedicalSource: r.MedicalSource, MedicalReviewer: r.MedicalReviewer, MedicalReviewedAt: r.MedicalReviewedAt,
			MatchType: "vector",
		})
	}
	if len(out) > topK {
		out = out[:topK]
	}
	return out, nil
}

// GetKnowledgeSourceContent 仅在从源文件重载时读取原始字节。
func (s *Store) GetKnowledgeSourceContent(documentID int64) ([]byte, error) {
	var row models.KnowledgeDocument
	if err := s.db.Where("id = ?", documentID).First(&row).Error; err != nil {
		return nil, err
	}
	return row.SourceContent, nil
}

// ReplaceKnowledgeParsedText 从原始文件重新解析后覆盖原稿和清洗稿，等待索引。
func (s *Store) ReplaceKnowledgeParsedText(documentID int64, title, rawText, cleanedText string) error {
	return s.db.Model(&models.KnowledgeDocument{}).Where("id = ?", documentID).
		Updates(map[string]interface{}{
			"title": title, "raw_text": rawText, "cleaned_text": cleanedText,
			"status": DocStatusQueued, "error_message": "", "updated_at": now(),
		}).Error
}

// resolveSearchScope None(空切片 nil) 兼容底层调用为全部可见库；[] 保持显式空范围。
func (s *Store) resolveSearchScope(userID string, knowledgeBaseIDs []int64) []int64 {
	if knowledgeBaseIDs != nil {
		return knowledgeBaseIDs
	}
	bases, err := s.ListVisibleKnowledgeBases(orLocal(userID))
	if err != nil {
		return []int64{}
	}
	ids := make([]int64, 0, len(bases))
	for _, b := range bases {
		ids = append(ids, b.ID)
	}
	return ids
}

func orLocal(userID string) string {
	if userID == "" {
		return "local"
	}
	return userID
}

// HasKnowledgeChunks 判断指定检索范围是否有就绪片段。
func (s *Store) HasKnowledgeChunks(embeddingModel, userID string, knowledgeBaseIDs []int64) (bool, error) {
	knowledgeBaseIDs = s.resolveSearchScope(userID, knowledgeBaseIDs)
	if len(knowledgeBaseIDs) == 0 {
		return false, nil
	}
	var id int64
	err := s.db.Raw(
		`SELECT c.id FROM knowledge_chunks c
		 JOIN knowledge_documents d ON d.id = c.document_id
		 JOIN knowledge_bases kb ON kb.id = d.knowledge_base_id
		 WHERE c.embedding_model = ? AND d.status = 'ready' AND kb.enabled = true
		   AND d.knowledge_base_id IN ? AND (kb.owner_id = ? OR kb.visibility = 'public')
		 LIMIT 1`,
		embeddingModel, knowledgeBaseIDs, userID,
	).Scan(&id).Error
	return err == nil && id > 0, err
}
