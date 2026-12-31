package store

import (
	"errors"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
)

// 模型供应商 / 模型条目（模型管理模块）读写。
// 归属校验：所有操作都带 user_id 条件，防止越权访问他人配置。

// CreateModelProvider 新增供应商配置。
func (s *Store) CreateModelProvider(row *models.ModelProvider) (*models.ModelProvider, error) {
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// ListModelProviders 列出用户的全部供应商，按创建时间正序（保持用户自定义顺序稳定）。
func (s *Store) ListModelProviders(userID string) ([]models.ModelProvider, error) {
	var rows []models.ModelProvider
	err := s.db.Where("user_id = ?", userID).Order("id ASC").Find(&rows).Error
	return rows, err
}

// GetModelProvider 按 ID 读取用户自己的供应商；不存在返回 nil。
func (s *Store) GetModelProvider(id int64, userID string) (*models.ModelProvider, error) {
	var row models.ModelProvider
	err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// UpdateModelProvider 更新供应商的可编辑字段（密文单独走 SetModelProviderCipher）。
func (s *Store) UpdateModelProvider(id int64, userID string, fields map[string]interface{}) error {
	fields["updated_at"] = now()
	return s.db.Model(&models.ModelProvider{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(fields).Error
}

// SetModelProviderCipher 补写加密后的 API Key 密文与末四位。
func (s *Store) SetModelProviderCipher(id int64, userID, cipherText, last4 string) error {
	return s.db.Model(&models.ModelProvider{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]interface{}{"api_key_cipher": cipherText, "key_last4": last4, "updated_at": now()}).Error
}

// DeleteModelProvider 删除供应商及其挂载的全部模型条目（事务内级联）。
func (s *Store) DeleteModelProvider(id int64, userID string) (bool, error) {
	err := s.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Where("id = ? AND user_id = ?", id, userID).Delete(&models.ModelProvider{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.Where("provider_id = ?", id).Delete(&models.ModelConfig{}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

// CreateModelConfig 新增模型条目。
func (s *Store) CreateModelConfig(row *models.ModelConfig) (*models.ModelConfig, error) {
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// ListModelConfigsByProvider 列出供应商下的模型条目。
func (s *Store) ListModelConfigsByProvider(providerID int64, userID string) ([]models.ModelConfig, error) {
	var rows []models.ModelConfig
	err := s.db.Where("provider_id = ? AND user_id = ?", providerID, userID).
		Order("sort_order ASC, id ASC").Find(&rows).Error
	return rows, err
}

// ListEnabledModelConfigs 列出用户全部启用的模型条目（聊天模型选择器数据源）。
func (s *Store) ListEnabledModelConfigs(userID string) ([]models.ModelConfig, error) {
	var rows []models.ModelConfig
	err := s.db.Where("user_id = ? AND enabled = ?", userID, true).
		Order("sort_order ASC, id ASC").Find(&rows).Error
	return rows, err
}

// GetModelConfig 按 ID 读取用户自己的模型条目；不存在返回 nil。
func (s *Store) GetModelConfig(id int64, userID string) (*models.ModelConfig, error) {
	var row models.ModelConfig
	err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&row).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// UpdateModelConfig 更新模型条目的可编辑字段。
func (s *Store) UpdateModelConfig(id int64, userID string, fields map[string]interface{}) error {
	fields["updated_at"] = now()
	return s.db.Model(&models.ModelConfig{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(fields).Error
}

// DeleteModelConfig 删除模型条目。
func (s *Store) DeleteModelConfig(id int64, userID string) (bool, error) {
	result := s.db.Where("id = ? AND user_id = ?", id, userID).Delete(&models.ModelConfig{})
	return result.RowsAffected > 0, result.Error
}

// SetSessionModelConfig 记录会话当前使用的模型条目（历史会话保留当时模型由消息侧处理）。
func (s *Store) SetSessionModelConfig(sessionID, userID string, modelConfigID int64) error {
	return s.db.Model(&models.ChatSession{}).
		Where("id = ? AND user_id = ?", sessionID, userID).
		Updates(map[string]interface{}{"model_config_id": modelConfigID, "updated_at": now()}).Error
}
