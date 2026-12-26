package store

import (
	"github.com/OWLGIANT/assistant/internal/models"
)

// 用户自带模型端点（BYOK）读写。API Key 只以密文落库。

// CreateUserLLMKey 新增一条模型端点配置。
func (s *Store) CreateUserLLMKey(row *models.UserLLMKey) (*models.UserLLMKey, error) {
	if err := s.db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// ListUserLLMKeys 列出用户的全部端点配置，按创建时间倒序。
func (s *Store) ListUserLLMKeys(userID string) ([]models.UserLLMKey, error) {
	var rows []models.UserLLMKey
	err := s.db.Where("user_id = ?", userID).Order("created_at DESC, id DESC").Find(&rows).Error
	return rows, err
}

// GetUserLLMKey 按 ID 读取用户自己的端点配置；不存在返回 nil。
func (s *Store) GetUserLLMKey(id int64, userID string) (*models.UserLLMKey, error) {
	var row models.UserLLMKey
	err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// DeleteUserLLMKey 删除用户自己的端点配置。
func (s *Store) DeleteUserLLMKey(id int64, userID string) (bool, error) {
	result := s.db.Where("id = ? AND user_id = ?", id, userID).Delete(&models.UserLLMKey{})
	return result.RowsAffected > 0, result.Error
}

// SetUserLLMKeyCipher 补写加密后的 API Key 密文与末四位。
func (s *Store) SetUserLLMKeyCipher(id int64, userID, cipherText, last4 string) error {
	return s.db.Model(&models.UserLLMKey{}).
		Where("id = ? AND user_id = ?", id, userID).
		Updates(map[string]interface{}{"api_key_cipher": cipherText, "key_last4": last4, "updated_at": now()}).Error
}
