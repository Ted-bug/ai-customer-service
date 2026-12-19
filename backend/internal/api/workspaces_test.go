package api

import (
	"net/http"
	"testing"
)

func TestWorkspaceZeroValuesAndPartialUpdate(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t, "admin", "admin123")

	resp, data := env.do(t, http.MethodPost, "/api/workspaces", token, map[string]any{
		"name": "确定性回答", "temperature": 0, "ragThreshold": 0,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("创建工作区失败: status=%d body=%v", resp.StatusCode, data)
	}
	id, _ := data["id"].(string)
	if data["temperature"] != float64(0) || data["ragThreshold"] != float64(0) {
		t.Fatalf("零值未被保留: %v", data)
	}
	if data["maxTokens"] != float64(2048) || data["enableRewrite"] != true {
		t.Fatalf("未传字段应使用默认值: %v", data)
	}

	resp, data = env.do(t, http.MethodPut, "/api/workspaces/"+id, token, map[string]any{
		"description": "只改描述",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("更新工作区失败: status=%d body=%v", resp.StatusCode, data)
	}
	if data["description"] != "只改描述" || data["name"] != "确定性回答" {
		t.Fatalf("更新结果不符: %v", data)
	}
	if data["temperature"] != float64(0) || data["ragThreshold"] != float64(0) {
		t.Fatalf("局部更新不应重置未传的零值字段: %v", data)
	}
}

func TestWorkspaceRejectsInvalidMode(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t, "admin", "admin123")
	resp, _ := env.do(t, http.MethodPost, "/api/workspaces", token, map[string]any{
		"name": "非法模式", "rerankMode": "magic",
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("非法模式应返回 400，实际 %d", resp.StatusCode)
	}
}
