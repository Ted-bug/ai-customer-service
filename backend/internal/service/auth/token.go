package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"time"
)

// TokenTTL 登录令牌有效期。
const TokenTTL = 7 * 24 * time.Hour

const tokenBytes = 32

// NewToken 生成明文令牌及用于落库的哈希。
// 数据库只保存哈希，即使库被读取也无法直接冒用登录态。
func NewToken() (raw, hash string, err error) {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("生成登录令牌失败: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, HashToken(raw), nil
}

// HashToken 计算令牌的 SHA-256 哈希（hex）。
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
