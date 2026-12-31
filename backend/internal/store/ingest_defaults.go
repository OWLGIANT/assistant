package store

import (
	"gorm.io/gorm/clause"

	"github.com/OWLGIANT/assistant/internal/models"
)

// 用户级入库与检索配置读写（对齐 Python get/save_ingest_defaults 与 get_retrieval_settings）。

// GetUserIngestDefaults 只按用户查找，首次读取时使用模型默认值。
func (s *Store) GetUserIngestDefaults(userID string) (*models.KnowledgeUserIngestDefaults, error) {
	var row models.KnowledgeUserIngestDefaults
	query := s.db.Where("user_id = ?", userID)
	result := query.Limit(1).Find(&row)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected > 0 {
		return &row, nil
	}

	// 其他请求可能已创建并修改配置，冲突时保留其设置并回读。
	row.UserID = userID
	created := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if created.Error != nil {
		return nil, created.Error
	}
	if created.RowsAffected == 0 {
		if err := query.Take(&row).Error; err != nil {
			return nil, err
		}
	}
	return &row, nil
}

// SaveUserIngestDefaults 更新当前用户默认参数与检索策略（只更新传入字段）。
func (s *Store) SaveUserIngestDefaults(userID string, values map[string]interface{}) (*models.KnowledgeUserIngestDefaults, error) {
	if _, err := s.GetUserIngestDefaults(userID); err != nil {
		return nil, err
	}
	updates := make(map[string]interface{}, len(values))
	for key, value := range values {
		// GORM 将 RRFK 映射到 rrfk，接口使用 rrf_k。
		if key == "rrf_k" {
			key = "RRFK"
		}
		updates[key] = value
	}
	if err := s.db.Model(&models.KnowledgeUserIngestDefaults{}).Where("user_id = ?", userID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetUserIngestDefaults(userID)
}
