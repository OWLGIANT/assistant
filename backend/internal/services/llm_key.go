package services

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// BYOK 密钥加密：以 APP_SECRET 为主密钥，按记录 ID 派生 AES-256-GCM 密钥，
// 密文以 "nonce||ciphertext" base64 存储；记录 ID 同时作为 AAD，
// 换库或串改记录都会解密失败。

var errLLMKeyCrypto = errors.New("密钥加解密失败：请检查 APP_SECRET 配置")

// deriveLLMKey 由主密钥与记录 ID 派生 AES-256 密钥。
func deriveLLMKey(master string, recordID int64) []byte {
	h := sha256.Sum256([]byte(master + ":" + strconv.FormatInt(recordID, 10)))
	return h[:]
}

// encryptLLMKey 加密 API Key，AAD 绑定记录 ID。
func EncryptLLMKey(master string, recordID int64, plaintext string) (string, error) {
	if master == "" {
		return "", errLLMKeyCrypto
	}
	block, err := aes.NewCipher(deriveLLMKey(master, recordID))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	aad := []byte(strconv.FormatInt(recordID, 10))
	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), aad)
	return base64.StdEncoding.EncodeToString(append(nonce, ciphertext...)), nil
}

// decryptLLMKey 解密 API Key。
func DecryptLLMKey(master string, recordID int64, encoded string) (string, error) {
	if master == "" {
		return "", errLLMKeyCrypto
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(deriveLLMKey(master, recordID))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("密文长度不足")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, []byte(strconv.FormatInt(recordID, 10)))
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// keyLast4 取密钥末四位用于展示。
func LLMKeyLast4(key string) string {
	if len(key) < 4 {
		return "****"
	}
	return key[len(key)-4:]
}
