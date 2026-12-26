// Package emailcode 邮箱验证码的纯逻辑：生成、校验、限频与进程内存存储。
// 不访问数据库、不发送邮件；由 service 层编排，发送通道由外部注入。
//
// 安全参数（对齐 SPARK 的成熟实践）：
//   - 验证码 6 位数字，有效期 10 分钟
//   - 同一邮箱 60 秒内不能重复发送，每小时最多 5 次
//   - 连续输错 5 次后验证码作废，需重新获取
//
// 存储在进程内存：仅适用于单实例部署，重启后验证码丢失，用户需重新发送。
package emailcode

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"
)

// 安全参数。
const (
	CodeDigits     = 6                // 验证码位数
	CodeTTL        = 10 * time.Minute // 验证码有效期
	ResendInterval = 60 * time.Second // 同邮箱重发间隔
	HourlyLimit    = 5                // 每小时每邮箱最多发送次数
	MaxAttempts    = 5                // 最大校验失败次数，超过后验证码作废
)

// 业务错误：service 层据此映射 HTTP 状态码与用户提示。
var (
	// ErrTooFrequent 发送过于频繁。
	ErrTooFrequent = errors.New("发送过于频繁，请稍后再试")
	// ErrHourlyLimit 超出每小时发送上限。
	ErrHourlyLimit = errors.New("发送次数已达上限，请 1 小时后再试")
	// ErrCodeExpired 验证码不存在或已过期。
	ErrCodeExpired = errors.New("验证码已过期，请重新获取")
	// ErrCodeMismatch 验证码错误。
	ErrCodeMismatch = errors.New("验证码错误")
	// ErrCodeLocked 失败次数过多，验证码已作废。
	ErrCodeLocked = errors.New("验证码已作废，请重新获取")
)

// record 单个邮箱的验证码状态。
type record struct {
	code      string
	expiresAt time.Time
	sentAt    time.Time
	attempts  int
	locked    bool
	// history 记录最近一小时内的发送时刻，用于限频。
	history []time.Time
}

// Store 验证码内存存储，并发安全。
type Store struct {
	mu      sync.Mutex
	records map[string]*record
	now     func() time.Time // 可注入时钟，便于测试
}

// NewStore 创建存储；可传自定义时钟，传 nil 使用真实时间。
func NewStore(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{records: make(map[string]*record), now: now}
}

// Generate 生成 6 位数字验证码。
func Generate() (string, error) {
	max := big.NewInt(1000000)
	n, err := rand.Int(rand.Reader, max)
	if err != nil {
		return "", err
	}
	// 补齐前导零，保证始终 6 位。
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// Normalize 归一化用户输入：去空白；非 6 位数字返回空串。
func Normalize(input string) string {
	var digits []byte
	for _, r := range input {
		if r == ' ' || r == '-' {
			continue
		}
		if r < '0' || r > '9' {
			return ""
		}
		digits = append(digits, byte(r))
	}
	if len(digits) != CodeDigits {
		return ""
	}
	return string(digits)
}

// Send 记录一次发送；触发重发间隔或每小时上限时返回错误，不覆盖已有验证码。
func (s *Store) Send(email, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()

	rec := s.sweep(email, now)
	if rec != nil {
		if now.Sub(rec.sentAt) < ResendInterval {
			return ErrTooFrequent
		}
		if len(rec.history) >= HourlyLimit {
			return ErrHourlyLimit
		}
	} else {
		rec = &record{}
		s.records[email] = rec
	}
	rec.code = code
	rec.expiresAt = now.Add(CodeTTL)
	rec.sentAt = now
	rec.attempts = 0
	rec.locked = false
	rec.history = append(rec.history, now)
	return nil
}

// Verify 校验并消费验证码；成功后立即作废，防止重复使用。
func (s *Store) Verify(email, code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()

	rec := s.sweep(email, now)
	if rec == nil || rec.locked || now.After(rec.expiresAt) {
		return ErrCodeExpired
	}
	if rec.code != code {
		rec.attempts++
		if rec.attempts >= MaxAttempts {
			rec.locked = true
			return ErrCodeLocked
		}
		return ErrCodeMismatch
	}
	// 校验成功：立即删除，一次性使用。
	delete(s.records, email)
	return nil
}

// RetryAfter 返回该邮箱距下次可发送的等待时长；无发送记录时为 0。
func (s *Store) RetryAfter(email string) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, exists := s.records[email]
	if !exists {
		return 0
	}
	wait := ResendInterval - s.now().Sub(rec.sentAt)
	if wait < 0 {
		return 0
	}
	return wait
}

// sweep 清理过期记录；返回仍然有效的记录，没有则返回 nil 并从 map 移除。
// 调用方必须已持有锁。
func (s *Store) sweep(email string, now time.Time) *record {
	rec, exists := s.records[email]
	if !exists {
		return nil
	}
	if now.After(rec.expiresAt) {
		delete(s.records, email)
		return nil
	}
	// 清理一小时前的发送历史。
	keep := rec.history[:0]
	for _, t := range rec.history {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	rec.history = keep
	return rec
}
