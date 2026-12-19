package api

import (
	"net/http"
	"strconv"
	"testing"
)

func TestReadyEndpointIsPublic(t *testing.T) {
	env := newTestEnv(t)
	resp, data := env.do(t, http.MethodGet, "/api/ready", "", nil, nil)
	if resp.StatusCode != http.StatusOK || data["status"] != "ready" {
		t.Fatalf("就绪检查应返回 200 ready: status=%d body=%v", resp.StatusCode, data)
	}
}

func TestLoginRateLimitedAfterRepeatedFailures(t *testing.T) {
	env := newTestEnv(t)
	for i := 0; i < loginMaxFailures; i++ {
		resp, _ := env.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{
			"username": "admin", "password": "wrong-password-1",
		}, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("第 %d 次错误登录应返回 401，实际 %d", i+1, resp.StatusCode)
		}
	}
	resp, data := env.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "admin", "password": "wrong-password-1",
	}, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("超过失败次数应返回 429，实际 %d body=%v", resp.StatusCode, data)
	}
	seconds, err := strconv.Atoi(resp.Header.Get("Retry-After"))
	if err != nil || seconds <= 0 {
		t.Fatalf("429 应返回正整数 Retry-After，实际 %q", resp.Header.Get("Retry-After"))
	}
	// 被限流期间即使密码正确也不应放行，避免暴力尝试绕过统计。
	tokenResp, _ := env.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": "admin", "password": "admin123",
	}, nil)
	if tokenResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("限流窗口内登录应保持 429，实际 %d", tokenResp.StatusCode)
	}
}

func TestRegisterEnforcesPasswordPolicyAndRateLimit(t *testing.T) {
	env := newTestEnv(t)
	cases := []struct {
		username string
		password string
	}{
		{"shortpw", "abc123"},
		{"letters", "abcdefgh"},
		{"digits", "12345678"},
	}
	for _, tc := range cases {
		resp, data := env.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
			"companyName": "测试企业", "username": tc.username, "password": tc.password,
		}, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("弱密码 %q 应返回 400，实际 %d body=%v", tc.password, resp.StatusCode, data)
		}
	}
	for i := len(cases); i < registerMaxPerIP; i++ {
		resp, _ := env.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
			"companyName": "测试企业", "username": "newowner", "password": "weak",
		}, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("未超限的注册请求应进入校验，实际 %d", resp.StatusCode)
		}
	}
	resp, data := env.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"companyName": "测试企业", "username": "newowner", "password": "weak",
	}, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("超过注册频率应返回 429，实际 %d body=%v", resp.StatusCode, data)
	}
}

func TestModelResponsesDoNotLeakAPIKey(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t, "admin", "admin123")
	resp, data := env.do(t, http.MethodPost, "/api/models", token, map[string]any{
		"model": "gpt-secret", "apiKey": "{{SECRET_inhke8o7}}",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("创建模型失败: status=%d body=%v", resp.StatusCode, data)
	}
	if _, leaked := data["apiKey"]; leaked {
		t.Fatalf("创建响应不应包含 apiKey: %v", data)
	}
	if data["hasApiKey"] != true {
		t.Fatalf("创建响应应标记 hasApiKey=true: %v", data)
	}
	_, list := env.do(t, http.MethodGet, "/api/models", token, nil, nil)
	raw, _ := list["models"].([]any)
	if len(raw) != 1 || raw[0].(map[string]any)["apiKey"] != nil || raw[0].(map[string]any)["hasApiKey"] != true {
		t.Fatalf("列表响应应脱敏 API Key: %v", list)
	}
}
