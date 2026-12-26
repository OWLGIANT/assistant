package email

import (
	"fmt"
	"strings"
)

// VerificationCodeHTML 生成验证码邮件正文。
// 深色主题、纯内联样式，不依赖外部资源；code 必须是 6 位数字。
func VerificationCodeHTML(code string, ttlMinutes int) string {
	spaced := strings.Join(strings.Split(code, ""), " ")
	return fmt.Sprintf(`<!DOCTYPE html>
<html>
<body style="margin:0;padding:24px;background:#0f1115;font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'PingFang SC','Microsoft YaHei',sans-serif;">
  <div style="max-width:480px;margin:0 auto;background:#161a22;border-radius:12px;padding:32px;border:1px solid #262c38;">
    <div style="font-size:14px;color:#8b93a3;letter-spacing:2px;">ASSISTANT</div>
    <h1 style="font-size:20px;color:#f5f6f8;margin:16px 0 8px;">注册验证码</h1>
    <p style="font-size:14px;color:#a8b0bf;line-height:1.6;margin:0 0 24px;">
      请在注册页面输入以下验证码完成验证：
    </p>
    <div style="background:#0f1115;border-radius:8px;padding:20px;text-align:center;">
      <span style="font-size:36px;font-weight:700;letter-spacing:6px;color:#e5b567;">%s</span>
    </div>
    <p style="font-size:13px;color:#6d7585;line-height:1.6;margin:20px 0 0;">
      验证码 %d 分钟内有效。如非本人操作，请忽略本邮件。
    </p>
  </div>
</body>
</html>`, spaced, ttlMinutes)
}

// VerificationCodeSubject 验证码邮件主题。
const VerificationCodeSubject = "Assistant 注册验证码"
