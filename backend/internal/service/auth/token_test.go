package auth

import "testing"

func TestNewToken(t *testing.T) {
	raw, hash, err := NewToken()
	if err != nil {
		t.Fatalf("生成令牌失败: %v", err)
	}
	if raw == "" || hash == "" {
		t.Fatal("令牌与哈希都不应为空")
	}
	if raw == hash {
		t.Fatal("明文令牌不应等于哈希")
	}
	if HashToken(raw) != hash {
		t.Fatal("哈希计算结果应与签发时一致")
	}

	raw2, _, err := NewToken()
	if err != nil {
		t.Fatalf("生成令牌失败: %v", err)
	}
	if raw == raw2 {
		t.Fatal("两次签发的令牌不应相同")
	}
}
