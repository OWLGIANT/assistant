package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
)

// tokenBytes 令牌的随机字节数，256 位熵足以抵御穷举。
const tokenBytes = 32

// NewToken 生成一个新的登录令牌（URL 安全的 Base64，不含填充）。
func NewToken() (string, error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// HashToken 计算令牌的哈希，数据库中只保存这个值。
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
