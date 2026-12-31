package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
)

func (s *Store) ListNotifications(userID string, before int64, limit int, unreadOnly bool) ([]models.Notification, int64, error) {
	var unread int64
	if err := s.db.Model(&models.Notification{}).Where("user_id = ? AND read_at IS NULL", userID).Count(&unread).Error; err != nil {
		return nil, 0, err
	}
	query := s.db.Where("user_id = ?", userID)
	if before > 0 {
		query = query.Where("id < ?", before)
	}
	if unreadOnly {
		query = query.Where("read_at IS NULL")
	}
	items := make([]models.Notification, 0)
	err := query.Order("id DESC").Limit(limit).Find(&items).Error
	return items, unread, err
}

func (s *Store) UnreadNotifications(userID string) (int64, error) {
	var count int64
	err := s.db.Model(&models.Notification{}).Where("user_id = ? AND read_at IS NULL", userID).Count(&count).Error
	return count, err
}

// ReadNotifications 按用户和已看到的最大 ID 标记，避免并发到达的消息被误标。
func (s *Store) ReadNotifications(userID string, id, through int64) error {
	query := s.db.Model(&models.Notification{}).Where("user_id = ? AND read_at IS NULL", userID)
	if id > 0 {
		query = query.Where("id = ?", id)
	} else {
		query = query.Where("id <= ?", through)
	}
	return query.Update("read_at", time.Now().UTC()).Error
}
