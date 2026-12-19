package api

import (
	"net/http"
	"testing"
)

func TestModelEndpointsMapServiceErrors(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t, "admin", "admin123")

	resp, data := env.do(t, http.MethodPost, "/api/models", token, map[string]any{"model": ""}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("空模型标识应返回 400: status=%d body=%v", resp.StatusCode, data)
	}

	resp, data = env.do(t, http.MethodPost, "/api/models/not_exists/default", token, nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("设置不存在的模型应返回 404: status=%d body=%v", resp.StatusCode, data)
	}

	resp, data = env.do(t, http.MethodDelete, "/api/models/not_exists", token, nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("删除不存在的模型应返回 404: status=%d body=%v", resp.StatusCode, data)
	}
}
