package services

import (
	"errors"

	"github.com/OWLGIANT/assistant/internal/auth"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
)

// ErrUserNotFound 用户不存在。
var ErrUserNotFound = errors.New("用户不存在")

// ErrEmailExists 邮箱已被注册。
var ErrEmailExists = errors.New("邮箱已被注册")

// ErrInvalidCredentials 邮箱或密码错误。
var ErrInvalidCredentials = errors.New("邮箱或密码错误")

// UserService 用户业务。
type UserService struct {
	store *store.Store
}

// NewUserService 创建用户服务。
func NewUserService(st *store.Store) *UserService {
	return &UserService{store: st}
}

// Register 注册新用户。
func (s *UserService) Register(email, password, lang string) (*models.User, error) {
	if s.store.EmailExists(email) {
		return nil, ErrEmailExists
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return nil, err
	}
	if lang == "" {
		lang = "zh"
	}
	user, err := s.store.CreateUser(email, hash, lang)
	if err != nil {
		return nil, ErrEmailExists
	}
	return user, nil
}

// Login 登录校验。
func (s *UserService) Login(email, password string) (*models.User, error) {
	user, err := s.store.GetUserByEmail(email)
	if err != nil || user == nil {
		return nil, ErrInvalidCredentials
	}
	if !auth.VerifyPassword(password, user.Password) {
		return nil, ErrInvalidCredentials
	}
	return user, nil
}

// Get 按 ID 查询用户。
func (s *UserService) Get(userID string) (*models.User, error) {
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return nil, ErrUserNotFound
	}
	return user, nil
}

// Update 更新用户字段。
func (s *UserService) Update(userID string, password, lang *string) (*models.User, error) {
	if _, err := s.store.GetUserByID(userID); err != nil {
		return nil, ErrUserNotFound
	}
	var passwordHash *string
	if password != nil && *password != "" {
		h, err := auth.HashPassword(*password)
		if err != nil {
			return nil, err
		}
		passwordHash = &h
	}
	return s.store.UpdateUser(userID, passwordHash, lang)
}

// Delete 注销用户。
func (s *UserService) Delete(userID string) error {
	ok, err := s.store.DeleteUser(userID)
	if err != nil {
		return err
	}
	if !ok {
		return ErrUserNotFound
	}
	return nil
}
