package store

import (
	"math"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// UserMemoryStoreMixin 用户长期记忆读写；所有更新和召回强制 user_id 条件。
type UserMemoryStoreMixin struct{}

// StoredUserMemory 供分析器和提示词使用的记忆条目。
type StoredUserMemory struct {
	ID              int64            `json:"id"`
	Content         string           `json:"content"`
	MemoryType      string           `json:"memory_type"`
	Status          string           `json:"status"`
	SourceKind      string           `json:"source_kind"`
	SourceSessionID string           `json:"source_session_id"`
	SourceMessageID *int64           `json:"source_message_id"`
	Similarity      float64          `json:"similarity"`
	Embedding       *pgvector.Vector `json:"-"`
}

func storedMemory(row *models.UserMemory, similarity float64) *StoredUserMemory {
	return &StoredUserMemory{
		ID:              row.ID,
		Content:         row.Content,
		MemoryType:      row.MemoryType,
		Status:          row.Status,
		SourceKind:      row.SourceKind,
		SourceSessionID: row.SourceSessionID,
		SourceMessageID: row.SourceMessageID,
		Similarity:      similarity,
		Embedding:       row.Embedding,
	}
}

// ListUserMemoriesForAnalysis 提供当前用户尚未失效的记忆。
func (s *Store) ListUserMemoriesForAnalysis(userID string, limit int) ([]*StoredUserMemory, error) {
	if limit <= 0 {
		limit = 50
	}
	var rows []models.UserMemory
	err := s.db.Where("user_id = ? AND status IN ?", userID, []string{"active", "tentative"}).
		Order("updated_at DESC, id DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*StoredUserMemory, 0, len(rows))
	for i := range rows {
		out = append(out, storedMemory(&rows[i], 0))
	}
	return out, nil
}

// AddUserMemory 新增记忆；助手推导强制 tentative，用户来源默认 active。
func (s *Store) AddUserMemory(userID, content, memoryType, sourceKind, sourceSessionID string, sourceMessageID *int64, embedding *pgvector.Vector) (*StoredUserMemory, error) {
	status := "active"
	if sourceKind == "assistant_derived" {
		status = "tentative"
	}
	row := &models.UserMemory{
		UserID:          userID,
		Content:         content,
		MemoryType:      memoryType,
		Status:          status,
		SourceKind:      sourceKind,
		SourceSessionID: sourceSessionID,
		SourceMessageID: sourceMessageID,
		Embedding:       embedding,
	}
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return storedMemory(row, 0), nil
}

// UpdateUserMemory 按 ID + user_id 修改正文。
func (s *Store) UpdateUserMemory(memoryID int64, userID, content, memoryType string, embedding *pgvector.Vector, sourceSessionID *string, sourceMessageID *int64) (bool, error) {
	values := map[string]interface{}{"content": content, "memory_type": memoryType, "updated_at": now()}
	if sourceSessionID != nil {
		values["source_session_id"] = *sourceSessionID
	}
	if sourceMessageID != nil {
		values["source_message_id"] = *sourceMessageID
	}
	if embedding != nil {
		values["embedding"] = embedding
	}
	result := s.db.Model(&models.UserMemory{}).Where("id = ? AND user_id = ?", memoryID, userID).Updates(values)
	return result.RowsAffected == 1, result.Error
}

// ReplaceUserMemory 同事务将旧记忆标为 superseded 并插入新记忆。
func (s *Store) ReplaceUserMemory(memoryID int64, userID, content, memoryType, sourceSessionID string, sourceMessageID int64, embedding *pgvector.Vector) (*StoredUserMemory, error) {
	var created models.UserMemory
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.UserMemory{}).
			Where("id = ? AND user_id = ? AND status = ?", memoryID, userID, "active").
			Updates(map[string]interface{}{"status": "superseded", "updated_at": now()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		created = models.UserMemory{
			UserID:          userID,
			Content:         content,
			MemoryType:      memoryType,
			Status:          "active",
			SourceKind:      "user_asserted",
			SourceSessionID: sourceSessionID,
			SourceMessageID: &sourceMessageID,
			Embedding:       embedding,
		}
		return tx.Create(&created).Error
	})
	if err != nil {
		return nil, err
	}
	return storedMemory(&created, 0), nil
}

// ForgetUserMemory 按 ID + user_id 软失效。
func (s *Store) ForgetUserMemory(memoryID int64, userID string) (bool, error) {
	result := s.db.Model(&models.UserMemory{}).Where("id = ? AND user_id = ?", memoryID, userID).
		Updates(map[string]interface{}{"status": "retracted", "updated_at": now()})
	return result.RowsAffected == 1, result.Error
}

// SearchUserMemories 检索 active 记忆，余弦相似度低于 min_similarity 不返回。
func (s *Store) SearchUserMemories(userID string, queryEmbedding pgvector.Vector, topK int, minSimilarity float64) ([]*StoredUserMemory, error) {
	if topK <= 0 {
		return nil, nil
	}
	var rows []models.UserMemory
	var err error
	if s.IsPostgres() {
		err = s.db.Raw(
			`SELECT * FROM user_memories
			 WHERE user_id = ? AND status = 'active' AND embedding IS NOT NULL
			   AND (embedding <=> ?) <= ?
			 ORDER BY (embedding <=> ?) ASC, id DESC LIMIT ?`,
			userID, queryEmbedding, 1.0-minSimilarity, queryEmbedding, topK,
		).Scan(&rows).Error
	} else {
		err = s.db.Where("user_id = ? AND status = 'active' AND embedding IS NOT NULL", userID).Find(&rows).Error
	}
	if err != nil {
		return nil, err
	}
	out := make([]*StoredUserMemory, 0, len(rows))
	for i := range rows {
		if rows[i].Embedding == nil {
			continue
		}
		sim := 1.0 - cosineDistance(queryEmbedding.Slice(), rows[i].Embedding.Slice())
		if sim >= minSimilarity {
			out = append(out, storedMemory(&rows[i], sim))
		}
	}
	if s.IsPostgres() && len(out) > topK {
		out = out[:topK]
	}
	return out, nil
}

// FindSimilarUserMemory 查找 active 近似记忆用于新增去重。
func (s *Store) FindSimilarUserMemory(userID string, embedding pgvector.Vector, minSimilarity float64) (*StoredUserMemory, error) {
	rows, err := s.SearchUserMemories(userID, embedding, 1, minSimilarity)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

func cosineDistance(a, b []float32) float64 {
	if len(a) != len(b) {
		return 2.0
	}
	var dot, an, bn float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		an += float64(a[i]) * float64(a[i])
		bn += float64(b[i]) * float64(b[i])
	}
	if an == 0 || bn == 0 {
		return 2.0
	}
	return 1.0 - dot/(math.Sqrt(an)*math.Sqrt(bn))
}
