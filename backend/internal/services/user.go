package services

import (
	"context"
	"errors"
	"time"

	"github.com/OWLGIANT/assistant/internal/auth"
	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/email"
	"github.com/OWLGIANT/assistant/pkg/emailcode"
)

// ErrUserNotFound 用户不存在。
var ErrUserNotFound = errors.New("用户不存在")

// ErrEmailExists 邮箱已被注册。
var ErrEmailExists = errors.New("邮箱已被注册")

// ErrInvalidCredentials 邮箱或密码错误。
var ErrInvalidCredentials = errors.New("邮箱或密码错误")

// ErrCodeInvalid 验证码格式错误（不是 6 位数字）。
var ErrCodeInvalid = errors.New("验证码格式错误")

// dummyHash 格式合法但永远不可能匹配的密码哈希。
// 邮箱不存在时仍然执行一次哈希计算，避免通过响应耗时判断邮箱是否已注册。
const dummyHash = "pbkdf2_sha256$200000$00000000000000000000000000000000$0000000000000000000000000000000000000000000000000000000000000000"

// UserService 用户业务。
type UserService struct {
	store      *store.Store
	sessionTTL time.Duration
	email      *email.Client
	codes      *emailcode.Store
}

// NewUserService 创建用户服务，会话有效期取自配置。
func NewUserService(st *store.Store, cfg *config.Settings) *UserService {
	hours := cfg.SessionTTLHours
	if hours <= 0 {
		hours = 168
	}
	return &UserService{
		store:      st,
		sessionTTL: time.Duration(hours) * time.Hour,
		email:      email.NewClient(cfg.EmailResendAPIKey, cfg.EmailFrom, cfg.EmailHTTPProxy),
		codes:      emailcode.NewStore(nil),
	}
}

// EmailVerificationEnabled 邮件服务是否已配置；启用后注册必须携带验证码。
func (s *UserService) EmailVerificationEnabled() bool {
	return s.email.Enabled()
}

// SendEmailCode 生成并发送注册验证码。
// 返回触发限频时距下次可发送的等待秒数。
func (s *UserService) SendEmailCode(ctx context.Context, emailAddr string) (int, error) {
	code, err := emailcode.Generate()
	if err != nil {
		return 0, err
	}
	if err := s.codes.Send(emailAddr, code); err != nil {
		if errors.Is(err, emailcode.ErrTooFrequent) {
			return int(emailcode.ResendInterval.Seconds()), err
		}
		return 0, err
	}
	if err := s.email.Send(ctx, email.SendRequest{
		To:      emailAddr,
		Subject: email.VerificationCodeSubject,
		HTML:    email.VerificationCodeHTML(code, int(emailcode.CodeTTL.Minutes())),
	}); err != nil {
		return 0, err
	}
	return 0, nil
}

// verifyRegistrationCode 校验注册验证码；邮件服务未启用时跳过（向后兼容）。
func (s *UserService) verifyRegistrationCode(emailAddr, code string) error {
	if !s.EmailVerificationEnabled() {
		return nil
	}
	normalized := emailcode.Normalize(code)
	if normalized == "" {
		return ErrCodeInvalid
	}
	return s.codes.Verify(emailAddr, normalized)
}

// Register 注册新用户。邮件服务已启用时必须携带正确的邮箱验证码。
func (s *UserService) Register(email, password, lang, code string) (*models.User, error) {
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

// Update 更新用户字段。修改密码后，除当前会话外的其他登录会话全部失效。
func (s *UserService) Update(userID string, password, lang *string, currentTokenHash string) (*models.User, error) {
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
	user, err := s.store.UpdateUser(userID, passwordHash, lang)
	if err != nil {
		return nil, err
	}
	if passwordHash != nil {
		if err := s.store.DeleteAuthSessionsForUserExcept(userID, currentTokenHash); err != nil {
			return nil, err
		}
	}
	return user, nil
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
