package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
)

// 用户级入库与检索配置读写（对齐 Python get/save_ingest_defaults 与 get_retrieval_settings）。

// GetUserIngestDefaults 读取用户默认值；首次读取继承旧全局配置或零值。
func (s *Store) GetUserIngestDefaults(userID string) (*models.KnowledgeUserIngestDefaults, error) {
	var row models.KnowledgeUserIngestDefaults
	err := s.db.Where("user_id = ?", userID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		row = models.KnowledgeUserIngestDefaults{
			UserID:       userID,
			ChunkSize:    700,
			ChunkOverlap: 100,
			MinChunkChars: 80,
			HeadingLevel: 6,
		}
		if err := s.db.Create(&row).Error; err != nil {
			return nil, err
		}
		return &row, nil
	} else if err != nil {
		return nil, err
	}
	return &row, nil
}

// SaveUserIngestDefaults 更新当前用户默认参数与检索策略（只更新传入字段）。
func (s *Store) SaveUserIngestDefaults(userID string, values map[string]interface{}) (*models.KnowledgeUserIngestDefaults, error) {
	if _, err := s.GetUserIngestDefaults(userID); err != nil {
		return nil, err
	}
	values["updated_at"] = time.Now().UTC()
	if err := s.db.Model(&models.KnowledgeUserIngestDefaults{}).Where("user_id = ?", userID).Updates(values).Error; err != nil {
		return nil, err
	}
	return s.GetUserIngestDefaults(userID)
}
