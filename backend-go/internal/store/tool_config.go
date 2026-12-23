package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"gorm.io/gorm"
)

// ToolConfigStoreMixin 工具偏好持久化。
type ToolConfigStoreMixin struct{}

// ToolConfigChangeRecord 一次独立开关写入。
type ToolConfigChangeRecord struct {
	Scope   string
	Target  string
	Enabled bool
}

// ListToolConfigs 返回用户全部覆盖项。
func (s *Store) ListToolConfigs(userID string) ([]models.UserToolConfig, error) {
	var rows []models.UserToolConfig
	err := s.db.Where("user_id = ?", userID).Find(&rows).Error
	return rows, err
}

// UpsertToolConfigs 同一事务内写入多项独立开关。
func (s *Store) UpsertToolConfigs(userID string, changes []ToolConfigChangeRecord) ([]models.UserToolConfig, error) {
	if len(changes) == 0 {
		return s.ListToolConfigs(userID)
	}
	now := time.Now().UTC()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, c := range changes {
			var row models.UserToolConfig
			res := tx.Where("user_id = ? AND scope = ? AND target = ?", userID, c.Scope, c.Target).First(&row)
			if res.Error == gorm.ErrRecordNotFound {
				row = models.UserToolConfig{UserID: userID, Scope: c.Scope, Target: c.Target, Enabled: c.Enabled, UpdatedAt: now}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
			} else if res.Error != nil {
				return res.Error
			} else {
				if err := tx.Model(&row).Updates(map[string]interface{}{"enabled": c.Enabled, "updated_at": now}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.ListToolConfigs(userID)
}

// DeleteToolConfigs 恢复默认时删除用户全部覆盖项。
func (s *Store) DeleteToolConfigs(userID string) error {
	return s.db.Where("user_id = ?", userID).Delete(&models.UserToolConfig{}).Error
}
