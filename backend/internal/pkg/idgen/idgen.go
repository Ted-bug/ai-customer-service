// Package idgen 提供统一的 ID 生成工具。
package idgen

import (
	"crypto/rand"
	"encoding/hex"

	"github.com/google/uuid"
)

// New 生成带业务前缀的短 ID，例如 sess_xxx。
func New(prefix string) string {
	id := uuid.NewString()
	if prefix == "" {
		return id
	}
	return prefix + "_" + id
}

// Short 生成 12 位随机字符串，用于文件名等场景。
func Short() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return uuid.NewString()[:12]
	}
	return hex.EncodeToString(buf)
}
