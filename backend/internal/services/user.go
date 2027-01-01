package services

import (
	"context"
	"errors"
	"log"
	"math"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/auth"
	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/email"
)

// ErrUserNotFound 用户不存在。
var ErrUserNotFound = errors.New("用户不存在")

// ErrEmailExists 邮箱已被注册。
var ErrEmailExists = errors.New("邮箱已被注册")

// ErrInvalidCredentials 邮箱或密码错误。
var ErrInvalidCredentials = errors.New("邮箱或密码错误")

// ErrCodeInvalid 验证码格式错误（不是 6 位数字）。
var ErrCodeInvalid = errors.New("验证码格式错误")
var ErrEmailUnavailable = errors.New("邮箱验证服务暂不可用，请联系管理员")
var ErrEmailSendFailed = errors.New("验证码发送失败，请稍后重试")
var ErrInvalidUserSettings = errors.New("用户设置无效")
var ErrCurrentPassword = errors.New("当前密码不正确")

// dummyHash 格式合法但永远不可能匹配的密码哈希。
// 邮箱不存在时仍然执行一次哈希计算，避免通过响应耗时判断邮箱是否已注册。
const dummyHash = "pbkdf2_sha256$200000$00000000000000000000000000000000$0000000000000000000000000000000000000000000000000000000000000000"

// UserService 用户业务。
type UserService struct {
	store                *store.Store
	sessionTTL           time.Duration
	email                *email.Client
	verificationRequired bool
}

// NewUserService 创建用户服务，会话有效期取自配置。
func NewUserService(st *store.Store, cfg *config.Settings) *UserService {
	hours := cfg.SessionTTLHours
	if hours <= 0 {
		hours = 168
	}
	return &UserService{
		store:                st,
		sessionTTL:           time.Duration(hours) * time.Hour,
		email:                email.NewClient(cfg.EmailResendAPIKey, cfg.EmailFrom, cfg.EmailHTTPProxy),
		verificationRequired: cfg.EmailVerificationRequired || cfg.EmailResendAPIKey != "",
	}
}

// EmailVerificationEnabled 邮件服务是否已配置；启用后注册必须携带验证码。
func (s *UserService) EmailVerificationEnabled() bool {
	return s.verificationRequired
}

func (s *UserService) EmailDeliveryAvailable() bool { return s.email.Enabled() }

// SendEmailCode 生成并发送注册验证码。
// 返回触发限频时距下次可发送的等待秒数。
func (s *UserService) SendEmailCode(ctx context.Context, emailAddr string) (int, error) {
	if !s.EmailDeliveryAvailable() {
		return 0, ErrEmailUnavailable
	}
	emailAddr = strings.ToLower(strings.TrimSpace(emailAddr))
	if s.store.EmailExists(emailAddr) {
		return 0, ErrEmailExists
	}
	code, err := email.Generate()
	if err != nil {
		return 0, err
	}
	hash, err := auth.HashPassword(code)
	if err != nil {
		return 0, err
	}
	wait, err := s.store.ReserveEmailCode(emailAddr, hash)
	if err != nil {
		return int(math.Ceil(wait.Seconds())), err
	}
	err = s.email.Send(ctx, email.SendRequest{
		To: emailAddr, Subject: email.VerificationCodeSubject,
		HTML: email.VerificationCodeHTML(code, int(email.CodeTTL.Minutes())),
	})
	if err != nil {
		log.Printf("发送注册验证码失败: %v", err)
		if markErr := s.store.SetEmailCodeDelivered(emailAddr, hash, false); markErr != nil {
			return 0, markErr
		}
		return int(email.ResendInterval.Seconds()), ErrEmailSendFailed
	}
	if err := s.store.SetEmailCodeDelivered(emailAddr, hash, true); err != nil {
		return 0, err
	}
	return int(email.ResendInterval.Seconds()), nil
}

func (s *UserService) verifyRegistrationCode(emailAddr, code string) error {
	if !s.EmailVerificationEnabled() {
		return nil
	}
	if !s.EmailDeliveryAvailable() {
		// 邮件服务不可用时降级为免验证码注册，避免注册入口被完全卡死。
		// 发码接口（SendEmailCode）仍会对用户明确提示服务不可用。
		return nil
	}
	normalized := email.Normalize(code)
	if normalized == "" {
		return ErrCodeInvalid
	}
	return s.store.VerifyEmailCode(emailAddr, normalized)
}

// Register 注册新用户。邮件服务已启用时必须携带正确的邮箱验证码。
func (s *UserService) Register(email, password, lang, code string) (*models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if lang != "" && lang != "zh" && lang != "en" {
		return nil, ErrInvalidUserSettings
	}
	if s.store.EmailExists(email) {
		return nil, ErrEmailExists
	}
	if err := s.verifyRegistrationCode(email, code); err != nil {
		return nil, err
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
		// 并发注册或预检查遗漏时，唯一约束冲突表现为插入失败；此时才认定邮箱已注册，
		// 其余错误（连接失败等）原样返回，避免把数据库故障误报成“邮箱已被注册”。
		if s.store.EmailExists(email) {
			return nil, ErrEmailExists
		}
		return nil, err
	}
	return user, nil
}

// Login 校验密码并签发登录令牌。
// 返回的明文令牌只在本次响应中出现一次，服务端仅保存其哈希。
func (s *UserService) Login(email, password string) (*models.User, string, error) {
	user, err := s.store.GetUserByEmail(email)
	if err != nil || user == nil {
		user, err = s.store.GetUserByEmail(strings.ToLower(strings.TrimSpace(email)))
	}
	if err != nil || user == nil {
		_ = auth.VerifyPassword(password, dummyHash)
		return nil, "", ErrInvalidCredentials
	}
	if !auth.VerifyPassword(password, user.Password) {
		return nil, "", ErrInvalidCredentials
	}

	token, err := auth.NewToken()
	if err != nil {
		return nil, "", err
	}
	now := time.Now().UTC()
	if _, err := s.store.DeleteExpiredAuthSessions(now); err != nil {
		return nil, "", err
	}
	if err := s.store.CreateAuthSession(auth.HashToken(token), user.ID, now.Add(s.sessionTTL)); err != nil {
		return nil, "", err
	}
	return user, token, nil
}

// Logout 注销当前会话。
func (s *UserService) Logout(tokenHash string) error {
	return s.store.DeleteAuthSession(tokenHash)
}

// SessionTTL 返回会话有效期。
func (s *UserService) SessionTTL() time.Duration {
	return s.sessionTTL
}

// Get 按 ID 查询用户。
func (s *UserService) Get(userID string) (*models.User, error) {
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return nil, ErrUserNotFound
	}
	return user, nil
}

// UserUpdate 仅保存客户端明确提交的字段。
type UserUpdate struct {
	Password             *string `json:"password"`
	CurrentPassword      *string `json:"current_password"`
	Lang                 *string `json:"lang"`
	Theme                *string `json:"theme"`
	SendKey              *string `json:"send_key"`
	ContentSafetyEnabled *bool   `json:"content_safety_enabled"`
	DefaultModelID       *int64  `json:"default_model_id"`
}

func (s *UserService) Update(userID string, req UserUpdate, currentTokenHash string) (*models.User, error) {
	user, err := s.store.GetUserByID(userID)
	if err != nil {
		return nil, ErrUserNotFound
	}
	values := map[string]interface{}{}
	if req.Lang != nil {
		if *req.Lang != "zh" && *req.Lang != "en" {
			return nil, ErrInvalidUserSettings
		}
		values["lang"] = *req.Lang
	}
	if req.Theme != nil {
		if *req.Theme != "light" && *req.Theme != "dark" && *req.Theme != "system" {
			return nil, ErrInvalidUserSettings
		}
		values["theme"] = *req.Theme
	}
	if req.SendKey != nil {
		if *req.SendKey != "enter" && *req.SendKey != "modifier" {
			return nil, ErrInvalidUserSettings
		}
		values["send_key"] = *req.SendKey
	}
	if req.ContentSafetyEnabled != nil {
		values["content_safety_enabled"] = *req.ContentSafetyEnabled
	}
	if req.DefaultModelID != nil {
		if *req.DefaultModelID < 0 {
			return nil, ErrInvalidUserSettings
		}
		if *req.DefaultModelID > 0 {
			if _, err := s.store.GetUserLLMKey(*req.DefaultModelID, userID); err != nil {
				return nil, ErrInvalidUserSettings
			}
		}
		values["default_model_id"] = *req.DefaultModelID
	}
	if req.Password != nil {
		if len([]rune(*req.Password)) < 8 || len([]rune(*req.Password)) > 64 {
			return nil, ErrInvalidUserSettings
		}
		if req.CurrentPassword == nil || !auth.VerifyPassword(*req.CurrentPassword, user.Password) {
			return nil, ErrCurrentPassword
		}
		hash, err := auth.HashPassword(*req.Password)
		if err != nil {
			return nil, err
		}
		values["password"] = hash
	}
	return s.store.SaveUserSettings(user, values, currentTokenHash)
}

func (s *UserService) ListNotifications(userID string, before int64, limit int, unread bool) ([]models.Notification, int64, error) {
	return s.store.ListNotifications(userID, before, limit, unread)
}

func (s *UserService) UnreadNotifications(userID string) (int64, error) {
	return s.store.UnreadNotifications(userID)
}

func (s *UserService) ReadNotifications(userID string, id, through int64) error {
	return s.store.ReadNotifications(userID, id, through)
}

// Delete 注销用户，并注销其全部登录会话。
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
