// Package auth 提供账号密码哈希、登录令牌签发与注册/登录/鉴权服务。
package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	// PasswordIterations PBKDF2-HMAC-SHA256 迭代次数。
	PasswordIterations = 120000
	// PasswordKeyLength 派生密钥长度（字节）。
	PasswordKeyLength  = 32
	passwordSaltLength = 16
	passwordPrefix     = "pbkdf2_sha256"
)

// HashPassword 使用随机盐生成密码哈希。
// 存储格式：pbkdf2_sha256$迭代次数$盐(hex)$密钥(hex)。
func HashPassword(password string) (string, error) {
	if strings.TrimSpace(password) == "" {
		return "", fmt.Errorf("密码不能为空")
	}
	salt := make([]byte, passwordSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("生成密码盐失败: %w", err)
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, PasswordIterations, PasswordKeyLength)
	if err != nil {
		return "", fmt.Errorf("派生密码密钥失败: %w", err)
	}
	return fmt.Sprintf("%s$%d$%s$%s", passwordPrefix, PasswordIterations,
		hex.EncodeToString(salt), hex.EncodeToString(key)), nil
}

// VerifyPassword 校验明文密码与存储哈希是否匹配。
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != passwordPrefix {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations <= 0 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}
