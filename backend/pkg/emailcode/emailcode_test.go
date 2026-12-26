package emailcode

import (
	"errors"
	"testing"
	"time"
)

// fakeClock 可推进的测试时钟。
type fakeClock struct{ current time.Time }

func (c *fakeClock) Now() time.Time { return c.current }

func (c *fakeClock) advance(d time.Duration) { c.current = c.current.Add(d) }

func newTestStore() (*Store, *fakeClock) {
	clock := &fakeClock{current: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	return NewStore(clock.Now), clock
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "纯数字", input: "123456", want: "123456"},
		{name: "带空格", input: " 123 456 ", want: "123456"},
		{name: "带连字符", input: "12-34-56", want: "123456"},
		{name: "位数不足", input: "12345", want: ""},
		{name: "位数超出", input: "1234567", want: ""},
		{name: "含字母", input: "12345a", want: ""},
		{name: "空串", input: "", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Normalize(tt.input); got != tt.want {
				t.Fatalf("Normalize(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGenerate(t *testing.T) {
	for i := 0; i < 20; i++ {
		code, err := Generate()
		if err != nil {
			t.Fatalf("Generate() err = %v", err)
		}
		if Normalize(code) == "" {
			t.Fatalf("生成的验证码不是 6 位数字: %q", code)
		}
	}
}

func TestSendAndVerify(t *testing.T) {
	store, _ := newTestStore()
	if err := store.Send("a@b.com", "123456"); err != nil {
		t.Fatalf("Send() err = %v", err)
	}
	if err := store.Verify("a@b.com", "123456"); err != nil {
		t.Fatalf("Verify() err = %v", err)
	}
	// 成功后一次性消费：再次校验应提示过期。
	if err := store.Verify("a@b.com", "123456"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("消费后再次校验 err = %v, want ErrCodeExpired", err)
	}
}

func TestVerifyExpired(t *testing.T) {
	store, clock := newTestStore()
	if err := store.Send("a@b.com", "123456"); err != nil {
		t.Fatalf("Send() err = %v", err)
	}
	clock.advance(CodeTTL + time.Second)
	if err := store.Verify("a@b.com", "123456"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("过期后 err = %v, want ErrCodeExpired", err)
	}
}

func TestResendInterval(t *testing.T) {
	store, clock := newTestStore()
	if err := store.Send("a@b.com", "123456"); err != nil {
		t.Fatalf("第一次发送 err = %v", err)
	}
	if err := store.Send("a@b.com", "654321"); !errors.Is(err, ErrTooFrequent) {
		t.Fatalf("间隔内重发 err = %v, want ErrTooFrequent", err)
	}
	// 重发被拒绝后，原验证码仍然有效。
	if err := store.Verify("a@b.com", "123456"); err != nil {
		t.Fatalf("原验证码应仍有效: %v", err)
	}
	clock.advance(ResendInterval)
	if err := store.Send("a@b.com", "654321"); err != nil {
		t.Fatalf("间隔后重发 err = %v", err)
	}
	if err := store.Verify("a@b.com", "654321"); err != nil {
		t.Fatalf("新验证码应有效: %v", err)
	}
}

func TestHourlyLimit(t *testing.T) {
	store, clock := newTestStore()
	email := "a@b.com"
	for i := 0; i < HourlyLimit; i++ {
		if err := store.Send(email, "123456"); err != nil {
			t.Fatalf("第 %d 次发送 err = %v", i+1, err)
		}
		clock.advance(ResendInterval) // 只绕过重发间隔，不绕过小时上限
	}
	if err := store.Send(email, "123456"); !errors.Is(err, ErrHourlyLimit) {
		t.Fatalf("超限 err = %v, want ErrHourlyLimit", err)
	}
	clock.advance(time.Hour)
	if err := store.Send(email, "123456"); err != nil {
		t.Fatalf("1 小时后 err = %v", err)
	}
}

func TestMaxAttempts(t *testing.T) {
	store, _ := newTestStore()
	if err := store.Send("a@b.com", "123456"); err != nil {
		t.Fatalf("Send() err = %v", err)
	}
	for i := 0; i < MaxAttempts-1; i++ {
		if err := store.Verify("a@b.com", "000000"); !errors.Is(err, ErrCodeMismatch) {
			t.Fatalf("第 %d 次错码 err = %v, want ErrCodeMismatch", i+1, err)
		}
	}
	if err := store.Verify("a@b.com", "000000"); !errors.Is(err, ErrCodeLocked) {
		t.Fatalf("第 %d 次错码 err = %v, want ErrCodeLocked", MaxAttempts, err)
	}
	// 作废后即使输入正确也拒绝。
	if err := store.Verify("a@b.com", "123456"); err == nil {
		t.Fatal("作废后正确验证码不应通过")
	}
}

func TestDifferentEmailsIsolated(t *testing.T) {
	store, _ := newTestStore()
	if err := store.Send("a@b.com", "123456"); err != nil {
		t.Fatalf("Send() err = %v", err)
	}
	if err := store.Send("c@d.com", "654321"); err != nil {
		t.Fatalf("不同邮箱不应受重发间隔限制: %v", err)
	}
	if err := store.Verify("c@d.com", "654321"); err != nil {
		t.Fatalf("Verify() err = %v", err)
	}
}
