// Package auth 提供与 Python 后端完全一致的密码哈希/校验。
//
// Python 端使用 PBKDF2-SHA256，200000 轮，存储格式为
// "pbkdf2_sha256${rounds}${salt}${hexdigest}"，直接替换时需保证已有用户可登录。
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

const pbkdf2Rounds = 200000

// HashPassword 使用 PBKDF2-SHA256 对明文密码加密，格式与 Python 端一致。
func HashPassword(plain string) (string, error) {
	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil {
		return "", err
	}
	salt := hex.EncodeToString(saltBytes)
	digest := pbkdf2.Key([]byte(plain), []byte(salt), pbkdf2Rounds, sha256.Size, sha256.New)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s", pbkdf2Rounds, salt, hex.EncodeToString(digest)), nil
}

// VerifyPassword 校验明文密码与存储哈希是否匹配。
func VerifyPassword(plain, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 {
		return false
	}
	if parts[0] != "pbkdf2_sha256" {
		return false
	}
	rounds, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	salt := parts[2]
	expected := parts[3]
	calc := pbkdf2.Key([]byte(plain), []byte(salt), rounds, sha256.Size, sha256.New)
	return hmac.Equal([]byte(hex.EncodeToString(calc)), []byte(expected))
}

// VerifyPasswordBytes 常量时间比较字节切片。
func VerifyPasswordBytes(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
