package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
)

// KnowledgeBaseStoreMixin 知识库与绑定读写。
type KnowledgeBaseStoreMixin struct{}

// KnowledgeBaseSummary 知识库列表项及管理权限。
type KnowledgeBaseSummary struct {
	GraphMode   string    `json:"graph_mode"`
	ID          int64     `json:"id"`
	OwnerID     string    `json:"owner_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Visibility  string    `json:"visibility"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	IsOwner     bool      `json:"is_owner"`
}

func kbSummary(row *models.KnowledgeBase, userID string) *KnowledgeBaseSummary {
	desc := row.Description
	if desc == "" {
		desc = ""
	}
	return &KnowledgeBaseSummary{
		ID:      row.ID,
		OwnerID: row.OwnerID, GraphMode: row.GraphMode,
		Name:        row.Name,
		Description: desc,
		Visibility:  row.Visibility,
		Enabled:     row.Enabled,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
		IsOwner:     userID != "" && row.OwnerID == userID,
	}
}

// CreateKnowledgeBase 创建知识库。
func (s *Store) CreateKnowledgeBase(ownerID, name, description, visibility string, enabled bool) (*KnowledgeBaseSummary, error) {
	if visibility == "" {
		visibility = "private"
	}
	row := &models.KnowledgeBase{
		OwnerID:     ownerID,
		Name:        name,
		Description: description,
		Visibility:  visibility,
		Enabled:     enabled,
	}
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return kbSummary(row, ownerID), nil
}

// GetKnowledgeBase 按 ID 查询知识库。
func (s *Store) GetKnowledgeBase(id int64, userID string) (*KnowledgeBaseSummary, error) {
	var row models.KnowledgeBase
	if err := s.db.Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	return kbSummary(&row, userID), nil
}

// ListVisibleKnowledgeBases 列出我拥有的全部库和其他用户公开的库。
func (s *Store) ListVisibleKnowledgeBases(userID string) ([]*KnowledgeBaseSummary, error) {
	var rows []models.KnowledgeBase
	err := s.db.Where("owner_id = ? OR visibility = ?", userID, "public").
		Order("id ASC").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]*KnowledgeBaseSummary, 0, len(rows))
	for i := range rows {
		out = append(out, kbSummary(&rows[i], userID))
	}
	return out, nil
}

// UpdateKnowledgeBase 按 ID 更新元数据。
func (s *Store) UpdateKnowledgeBase(id int64, values map[string]interface{}) (*KnowledgeBaseSummary, error) {
	values["updated_at"] = time.Now().UTC()
	if err := s.db.Model(&models.KnowledgeBase{}).Where("id = ?", id).Updates(values).Error; err != nil {
		return nil, err
	}
	return s.GetKnowledgeBase(id, "")
}

// DeleteKnowledgeBase 删除知识库及其文档、片段、绑定、审计，返回删除的文档数量。
func (s *Store) DeleteKnowledgeBase(id int64) (int, error) {
	var count int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var row models.KnowledgeBase
		if err := tx.Where("id = ?", id).First(&row).Error; err != nil {
			return err
		}
		var docIDs []int64
		if err := tx.Model(&models.KnowledgeDocument{}).Where("knowledge_base_id = ?", id).Pluck("id", &docIDs).Error; err != nil {
			return err
		}
		count = int64(len(docIDs))
		if len(docIDs) > 0 {
			if err := tx.Where("document_id IN ?", docIDs).Delete(&models.KnowledgeGraphEdge{}).Error; err != nil {
				return err
			}
			if err := tx.Where("document_id IN ?", docIDs).Delete(&models.KnowledgeChunk{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("knowledge_base_id = ?", id).Delete(&models.KnowledgeDocument{}).Error; err != nil {
			return err
		}
		if err := tx.Where("knowledge_base_id = ?", id).Delete(&models.ChatSessionKnowledgeBase{}).Error; err != nil {
			return err
		}
		if err := tx.Where("knowledge_base_id = ?", id).Delete(&models.AgentKnowledgeBase{}).Error; err != nil {
			return err
		}
		if err := tx.Where("knowledge_base_id = ?", id).Delete(&models.KnowledgeAuditLog{}).Error; err != nil {
			return err
		}
		return tx.Delete(&row).Error
	})
	return int(count), err
}

// EnsureDefaultKnowledgeBase 返回用户的第一个库，没有时创建默认私有库。
func (s *Store) EnsureDefaultKnowledgeBase(ownerID string) (int64, error) {
	var row models.KnowledgeBase
	err := s.db.Where("owner_id = ?", ownerID).Order("id ASC").Limit(1).First(&row).Error
	if err == nil {
		return row.ID, nil
	}
	if err != gorm.ErrRecordNotFound {
		return 0, err
	}
	created, err := s.CreateKnowledgeBase(ownerID, "默认知识库", "", "private", true)
	if err != nil {
		return 0, err
	}
	return created.ID, nil
}

// SetSessionKnowledgeBases 整体替换会话绑定并标记为显式配置。
func (s *Store) SetSessionKnowledgeBases(sessionID string, kbIDs []int64) error {
	unique := dedupeIDs(kbIDs)
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("session_id = ?", sessionID).Delete(&models.ChatSessionKnowledgeBase{}).Error; err != nil {
			return err
		}
		for _, id := range unique {
			if err := tx.Create(&models.ChatSessionKnowledgeBase{SessionID: sessionID, KnowledgeBaseID: id}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&models.ChatSession{}).Where("id = ?", sessionID).
			Update("knowledge_bases_configured", true).Error
	})
}

// ListSessionKnowledgeBaseIDs 按绑定顺序返回会话知识库 ID。
func (s *Store) ListSessionKnowledgeBaseIDs(sessionID string) ([]int64, error) {
	var ids []int64
	err := s.db.Model(&models.ChatSessionKnowledgeBase{}).
		Where("session_id = ?", sessionID).Order("knowledge_base_id ASC").Pluck("knowledge_base_id", &ids).Error
	return ids, err
}

// SetAgentKnowledgeBases 整体替换当前用户的 Agent 默认绑定。
func (s *Store) SetAgentKnowledgeBases(userID, agentID string, kbIDs []int64) error {
	unique := dedupeIDs(kbIDs)
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ? AND agent_id = ?", userID, agentID).Delete(&models.AgentKnowledgeBase{}).Error; err != nil {
			return err
		}
		for _, id := range unique {
			if err := tx.Create(&models.AgentKnowledgeBase{UserID: userID, AgentID: agentID, KnowledgeBaseID: id}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ListAgentKnowledgeBaseIDs 返回当前用户的 Agent 默认知识库 ID。
func (s *Store) ListAgentKnowledgeBaseIDs(userID, agentID string) ([]int64, error) {
	var ids []int64
	err := s.db.Model(&models.AgentKnowledgeBase{}).
		Where("user_id = ? AND agent_id = ?", userID, agentID).
		Order("knowledge_base_id ASC").Pluck("knowledge_base_id", &ids).Error
	return ids, err
}

func dedupeIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// ListSearchableKnowledgeBaseIDs 自动检索只读取有权限且已启用的库 ID。
func (s *Store) ListSearchableKnowledgeBaseIDs(userID string) ([]int64, error) {
	ids := make([]int64, 0)
	err := s.db.Model(&models.KnowledgeBase{}).Where("enabled = ? AND (owner_id = ? OR visibility = ?)", true, userID, "public").Pluck("id", &ids).Error
	return ids, err
}
