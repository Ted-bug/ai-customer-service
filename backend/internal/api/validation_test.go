package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCreateSessionRejectsMissingReferences(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t, "admin", "admin123")

	for _, body := range []map[string]any{
		{"workspaceId": "ws_missing"},
		{"modelConfigId": "model_missing"},
	} {
		resp, data := env.do(t, http.MethodPost, "/api/sessions", token, body, nil)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("无效引用应返回 400，body=%v status=%d", body, resp.StatusCode)
		}
		if data["error"] == nil {
			t.Fatalf("应返回可读错误信息: %v", data)
		}
	}
}

func TestWriteErrorHidesInternalDetails(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/sessions", nil)
	logger := slog.New(slog.NewTextHandler(httptest.NewRecorder(), nil))
	writeError(rec, req, logger, errors.New("sql: UNIQUE constraint failed: secret_table.token"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("未知错误应返回 500，实际 %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	msg, _ := body["error"].(string)
	if strings.Contains(msg, "secret_table") || strings.Contains(msg, "sql:") {
		t.Fatalf("响应不应暴露内部错误细节: %s", msg)
	}
}
