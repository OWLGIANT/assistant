package store

import (
	"time"

	"github.com/OWLGIANT/assistant/internal/auth"
	"github.com/OWLGIANT/assistant/internal/models"
	emailpkg "github.com/OWLGIANT/assistant/pkg/email"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ReserveEmailCode 先占用发送额度，再发送邮件。多实例共用同一数据库。
func (s *Store) ReserveEmailCode(email, hash string) (time.Duration, error) {
	var retry time.Duration
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.EmailVerification{Email: email}).Error; err != nil {
			return err
		}
		var row models.EmailVerification
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "email = ?", email).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		if retry = emailpkg.ResendInterval - now.Sub(row.SentAt); retry > 0 {
			return emailpkg.ErrTooFrequent
		}
		recent := make([]time.Time, 0, emailpkg.HourlyLimit)
		for _, sent := range row.History {
			if now.Sub(sent) < time.Hour {
				recent = append(recent, sent)
			}
		}
		if len(recent) >= emailpkg.HourlyLimit {
			retry = time.Hour - now.Sub(recent[0])
			return emailpkg.ErrHourlyLimit
		}
		row.CodeHash, row.SentAt, row.ExpiresAt = hash, now, now.Add(emailpkg.CodeTTL)
		row.Attempts, row.Delivered, row.History = 0, false, append(recent, now)
		return tx.Save(&row).Error
	})
	return retry, err
}

func (s *Store) SetEmailCodeDelivered(email, hash string, delivered bool) error {
	values := map[string]interface{}{"delivered": delivered}
	if !delivered {
		values["code_hash"] = ""
	}
	return s.db.Model(&models.EmailVerification{}).Where("email = ? AND code_hash = ?", email, hash).Updates(values).Error
}

// VerifyEmailCode 校验与消费在同一事务内完成；输错次数也必须提交。
func (s *Store) VerifyEmailCode(email, code string) error {
	var validation error
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var row models.EmailVerification
		result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("email = ?", email).Limit(1).Find(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 || !row.Delivered || row.CodeHash == "" || !row.ExpiresAt.After(time.Now()) {
			validation = emailpkg.ErrCodeExpired
			return nil
		}
		if row.Attempts >= emailpkg.MaxAttempts {
			validation = emailpkg.ErrCodeLocked
			return nil
		}
		if !auth.VerifyPassword(code, row.CodeHash) {
			row.Attempts++
			validation = emailpkg.ErrCodeMismatch
			if row.Attempts >= emailpkg.MaxAttempts {
				validation = emailpkg.ErrCodeLocked
			}
			return tx.Save(&row).Error
		}
		row.CodeHash, row.Delivered = "", false
		return tx.Save(&row).Error
	})
	if err != nil {
		return err
	}
	return validation
}
