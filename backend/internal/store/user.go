package store

import (
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UserStoreMixin 用户表读写，只做持久化，业务判断在 services 层。
type UserStoreMixin struct{}

// CreateUser 插入一条用户记录（注册）。
func (s *Store) CreateUser(email, passwordHash, lang string) (*models.User, error) {
	if lang == "" {
		lang = "zh"
	}
	user := &models.User{
		ID:                   uuid.NewString(),
		Email:                email,
		Password:             passwordHash,
		Lang:                 lang,
		ContentSafetyEnabled: true,
	}
	if err := s.db.Create(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

// GetUserByID 按主键查用户。
func (s *Store) GetUserByID(userID string) (*models.User, error) {
	var user models.User
	err := s.db.Where("id = ?", userID).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// GetUserByEmail 按邮箱查用户。
func (s *Store) GetUserByEmail(email string) (*models.User, error) {
	var user models.User
	err := s.db.Where("email = ?", email).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// SaveUserSettings 原子更新设置、密码及其他会话状态。
func (s *Store) SaveUserSettings(user *models.User, values map[string]interface{}, keepToken string) (*models.User, error) {
	if len(values) == 0 {
		return user, nil
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		query := tx.Model(&models.User{}).Where("id = ?", user.ID)
		_, changingPassword := values["password"]
		if changingPassword {
			query = query.Where("password = ?", user.Password)
		}
		result := query.Updates(values)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrChatChanged
		}
		if changingPassword {
			if err := (&Store{db: tx}).DeleteAuthSessionsForUserExcept(user.ID, keepToken); err != nil {
				return err
			}
			return tx.Create(&models.Notification{UserID: user.ID, Kind: "password_changed"}).Error
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(user.ID)
}

// UpdateUser 只更新传入的字段。
func (s *Store) UpdateUser(userID string, passwordHash, lang *string) (*models.User, error) {
	values := map[string]interface{}{}
	if passwordHash != nil {
		values["password"] = *passwordHash
	}
	if lang != nil {
		values["lang"] = *lang
	}
	if len(values) == 0 {
		return s.GetUserByID(userID)
	}
	if err := s.db.Model(&models.User{}).Where("id = ?", userID).Updates(values).Error; err != nil {
		return nil, err
	}
	return s.GetUserByID(userID)
}

// DeleteUser 按主键删除用户，并同时注销其全部登录会话。
func (s *Store) DeleteUser(userID string) (bool, error) {
	var deleted bool
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", userID).Delete(&models.AuthSession{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&models.Notification{}).Error; err != nil {
			return err
		}
		result := tx.Where("id = ?", userID).Delete(&models.User{})
		deleted = result.RowsAffected > 0
		return result.Error
	})
	return deleted, err
}

// EmailExists 判断邮箱是否已注册。
func (s *Store) EmailExists(email string) bool {
	var count int64
	s.db.Model(&models.User{}).Where("LOWER(email) = LOWER(?)", email).Count(&count)
	return count > 0
}
