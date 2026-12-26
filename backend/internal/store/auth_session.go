package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
)

// CreateAuthSession 写入一条登录会话。
func (s *Store) CreateAuthSession(tokenHash, userID string, expiresAt time.Time) error {
	return s.db.Create(&models.AuthSession{
		TokenHash: tokenHash,
		UserID:    userID,
		CreatedAt: time.Now().UTC(),
		ExpiresAt: expiresAt,
	}).Error
}

// UserIDBySessionToken 按令牌哈希查找有效会话对应的用户，过期会话视为无效。
func (s *Store) UserIDBySessionToken(tokenHash string, now time.Time) (string, bool) {
	if tokenHash == "" {
		return "", false
	}
	// 用 Find 而不是 First：令牌不存在是预期情况，不应作为错误写进日志。
	var rows []models.AuthSession
	if err := s.db.Where("token_hash = ? AND expires_at > ?", tokenHash, now).Limit(1).Find(&rows).Error; err != nil {
		return "", false
	}
	if len(rows) == 0 {
		return "", false
	}
	return rows[0].UserID, true
}

// DeleteAuthSession 注销单个会话（登出）。
func (s *Store) DeleteAuthSession(tokenHash string) error {
	return s.db.Where("token_hash = ?", tokenHash).Delete(&models.AuthSession{}).Error
}

// DeleteAuthSessionsForUserExcept 删除用户除指定会话外的全部会话（修改密码时保留当前登录）。
func (s *Store) DeleteAuthSessionsForUserExcept(userID, keepTokenHash string) error {
	return s.db.Where("user_id = ? AND token_hash <> ?", userID, keepTokenHash).
		Delete(&models.AuthSession{}).Error
}

// DeleteExpiredAuthSessions 清理已过期的会话。
func (s *Store) DeleteExpiredAuthSessions(now time.Time) (int64, error) {
	result := s.db.Where("expires_at <= ?", now).Delete(&models.AuthSession{})
	return result.RowsAffected, result.Error
}
