package auth

import (
	"strings"
	"testing"
)

func TestHashPasswordAndVerify(t *testing.T) {
	hash, err := HashPassword("admin123")
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	if !strings.HasPrefix(hash, "pbkdf2_sha256$") {
		t.Fatalf("哈希格式不符合预期: %s", hash)
	}
	if strings.Contains(hash, "admin123") {
		t.Fatal("哈希中不应包含明文密码")
	}
	if !VerifyPassword("admin123", hash) {
		t.Fatal("正确密码校验失败")
	}
	if VerifyPassword("admin124", hash) {
		t.Fatal("错误密码不应通过校验")
	}
}

func TestHashPasswordUsesRandomSalt(t *testing.T) {
	first, err := HashPassword("same-password")
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	second, err := HashPassword("same-password")
	if err != nil {
		t.Fatalf("生成密码哈希失败: %v", err)
	}
	if first == second {
		t.Fatal("相同密码应生成不同哈希（随机盐）")
	}
}

func TestVerifyPasswordRejectsMalformedHash(t *testing.T) {
	cases := []string{"", "plain", "pbkdf2_sha256$abc$00$00", "pbkdf2_sha256$1000$zz$zz"}
	for _, encoded := range cases {
		if VerifyPassword("admin123", encoded) {
			t.Fatalf("非法哈希不应通过校验: %q", encoded)
		}
	}
}
