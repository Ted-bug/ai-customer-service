package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/service/auth"
	"github.com/aics/ai-customer-service/internal/bootstrap"
	"github.com/aics/ai-customer-service/internal/service/chat"
	"github.com/aics/ai-customer-service/internal/config"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/modelconfig"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/service/tenancy"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/service/workspace"
)

// lockedBuffer 并发安全的日志缓冲，便于断言 traceId 是否落日志。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type testEnv struct {
	server *httptest.Server
	logs   *lockedBuffer
}

// newTestEnv 组装一套真实 SQLite 的接口环境，覆盖鉴权、会话归属与企业隔离。
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := tenantctx.With(context.Background(), bootstrap.DemoYunshanTenantID)
	dir := t.TempDir()

	logs := &lockedBuffer{}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	sqlite.SetLogger(logger)

	store, err := sqlite.Open(ctx, filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	tenantRepo := sqlite.NewTenantRepo(store)
	userRepo := sqlite.NewUserRepo(store)
	tokenRepo := sqlite.NewAuthTokenRepo(store)
	sessionRepo := sqlite.NewSessionRepo(store)
	eventRepo := sqlite.NewEventRepo(store)
	modelRepo := sqlite.NewModelRepo(store)
	workspaceRepo := sqlite.NewWorkspaceRepo(store)
	reportRepo := sqlite.NewReportRepo(store)

	if _, err := bootstrap.EnsureTenants(ctx, tenantRepo, logger); err != nil {
		t.Fatalf("初始化演示企业失败: %v", err)
	}
	if err := bootstrap.EnsureUsers(ctx, userRepo, logger); err != nil {
		t.Fatalf("初始化演示账号失败: %v", err)
	}

	now := time.Now()
	ws := &domain.Workspace{
		ID: "ws_test", Name: "测试工作区", Temperature: 0.3, TopP: 0.9, MaxTokens: 2048,
		TopK: 4, RAGThreshold: 0.22, CreatedAt: now, UpdatedAt: now,
	}
	if err := workspaceRepo.Create(ctx, ws); err != nil {
		t.Fatalf("创建工作区失败: %v", err)
	}
	// 两家企业各有一条会话，用于验证跨企业/跨用户越权。
	if err := sessionRepo.Create(ctx, &domain.Session{
		ID: "sess_default", UserID: "web-user", Title: "默认企业会话",
		Status: domain.SessionActive, WorkspaceID: ws.ID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("创建默认企业会话失败: %v", err)
	}
	hctx := tenantctx.With(ctx, bootstrap.DemoHorizonTenantID)
	if err := sessionRepo.Create(hctx, &domain.Session{
		ID: "sess_horizon", UserID: "user_horizon_admin", Title: "星河会话",
		Status: domain.SessionActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("创建星河企业会话失败: %v", err)
	}

	authService := auth.NewService(userRepo, tokenRepo, tenantRepo, logger)
	cfg := &config.Config{AppName: "test", StaticDir: filepath.Join(dir, "static")}
	workspaceService := workspace.NewService(workspaceRepo)
	sessionService := chat.NewSessionService(sessionRepo, eventRepo, workspaceRepo, modelRepo)
	server := NewServer(cfg, logger, Deps{
		Tenants:        tenantRepo,
		TenantService:  tenancy.NewService(tenantRepo),
		Auth:           authService,
		SessionService: sessionService,
		ModelService:   modelconfig.NewService(modelRepo),
		Events:         eventRepo,
		Workspaces:     workspaceService,
		Reports:        reportRepo,
	})

	ts := httptest.NewServer(server.Handler())
	t.Cleanup(ts.Close)
	return &testEnv{server: ts, logs: logs}
}

func (e *testEnv) do(t *testing.T, method, path, token string, body any, headers map[string]string) (*http.Response, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求体失败: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.server.URL+path, reader)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.server.Client().Do(req)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	data := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &data)
	}
	return resp, data
}

func (e *testEnv) login(t *testing.T, username, password string) string {
	t.Helper()
	resp, data := e.do(t, http.MethodPost, "/api/auth/login", "", map[string]any{
		"username": username, "password": password,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("登录 %s 失败: status=%d body=%v", username, resp.StatusCode, data)
	}
	token, _ := data["token"].(string)
	if token == "" {
		t.Fatalf("登录 %s 未返回令牌: %v", username, data)
	}
	return token
}

func itemsOf(t *testing.T, data map[string]any) []map[string]any {
	t.Helper()
	raw, ok := data["items"].([]any)
	if !ok {
		t.Fatalf("响应缺少 items: %v", data)
	}
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("items 元素格式异常: %v", item)
		}
		out = append(out, m)
	}
	return out
}

func TestAuthRequiredAndPublicPaths(t *testing.T) {
	env := newTestEnv(t)

	if resp, _ := env.do(t, http.MethodGet, "/api/health", "", nil, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("健康检查应公开访问，实际 %d", resp.StatusCode)
	}

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/sessions"},
		{http.MethodGet, "/api/tenants"},
		{http.MethodGet, "/api/auth/me"},
		{http.MethodPost, "/api/sessions"},
	}
	for _, c := range cases {
		resp, data := env.do(t, c.method, c.path, "", nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s 未登录应返回 401，实际 %d", c.method, c.path, resp.StatusCode)
		}
		if _, ok := data["error"]; !ok {
			t.Fatalf("%s %s 应返回错误信息: %v", c.method, c.path, data)
		}
	}

	resp, _ := env.do(t, http.MethodGet, "/api/sessions", "invalid-token", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("非法令牌应返回 401，实际 %d", resp.StatusCode)
	}
}

func TestTenantFromLoginAndCrossAccessBlocked(t *testing.T) {
	env := newTestEnv(t)
	adminToken := env.login(t, "admin", "admin123")

	// 客户端传入其他企业的 X-Tenant-ID 不应生效，仍只返回登录身份所属企业的数据。
	resp, data := env.do(t, http.MethodGet, "/api/sessions", adminToken, nil,
		map[string]string{"X-Tenant-ID": bootstrap.DemoHorizonTenantID})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("查询会话失败: %d %v", resp.StatusCode, data)
	}
	sessions := itemsOf(t, data)
	if len(sessions) != 1 || sessions[0]["id"] != "sess_default" {
		t.Fatalf("X-Tenant-ID 不应影响租户推导，实际: %v", sessions)
	}

	// 跨企业会话按不存在处理。
	if resp, _ := env.do(t, http.MethodGet, "/api/sessions/sess_horizon", adminToken, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("跨企业读取会话应返回 404，实际 %d", resp.StatusCode)
	}
	if resp, _ := env.do(t, http.MethodGet, "/api/sessions/sess_horizon/messages", adminToken, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("跨企业读取消息应返回 404，实际 %d", resp.StatusCode)
	}

	// 星河科技账号只能看到自己的会话。
	horizonToken := env.login(t, "horizon", "horizon123")
	_, hdata := env.do(t, http.MethodGet, "/api/sessions", horizonToken, nil, nil)
	hsessions := itemsOf(t, hdata)
	if len(hsessions) != 1 || hsessions[0]["id"] != "sess_horizon" {
		t.Fatalf("星河企业会话隔离失效: %v", hsessions)
	}
	if resp, _ := env.do(t, http.MethodGet, "/api/sessions/sess_default", horizonToken, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("跨企业读取默认会话应返回 404，实际 %d", resp.StatusCode)
	}

	// 企业接口只返回自身，跨企业访问与修改都被拒绝。
	_, tdata := env.do(t, http.MethodGet, "/api/tenants", adminToken, nil, nil)
	tenants := itemsOf(t, tdata)
	if len(tenants) != 1 || tenants[0]["id"] != bootstrap.DemoYunshanTenantID {
		t.Fatalf("企业列表应只包含当前企业: %v", tenants)
	}
	if resp, _ := env.do(t, http.MethodGet, "/api/tenants/"+bootstrap.DemoHorizonTenantID, adminToken, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("跨企业查询应返回 404，实际 %d", resp.StatusCode)
	}
	if resp, _ := env.do(t, http.MethodPatch, "/api/tenants/"+bootstrap.DemoYunshanTenantID, horizonToken, map[string]any{"name": "恶意改名"}, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("跨企业修改应返回 404，实际 %d", resp.StatusCode)
	}
	if resp, _ := env.do(t, http.MethodPatch, "/api/tenants/"+bootstrap.DemoYunshanTenantID, adminToken, map[string]any{"name": "云杉商城"}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("管理员修改本企业应成功，实际 %d", resp.StatusCode)
	}
}

func TestRegisterCreatesOwnTenant(t *testing.T) {
	env := newTestEnv(t)

	resp, data := env.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"companyName": "测试新企业",
		"username":    "newowner",
		"password":    "secret123",
		"displayName": "新企业管理员",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("注册失败: %d %v", resp.StatusCode, data)
	}
	token, _ := data["token"].(string)
	if token == "" {
		t.Fatalf("注册未返回令牌: %v", data)
	}
	user, _ := data["user"].(map[string]any)
	tenant, _ := data["tenant"].(map[string]any)
	if user["role"] != domain.RoleOwner {
		t.Fatalf("注册人应为管理员: %v", user)
	}
	tenantID, _ := tenant["id"].(string)
	if tenantID == "" || tenantID == bootstrap.DemoYunshanTenantID {
		t.Fatalf("注册应创建独立企业: %v", tenant)
	}

	_, sdata := env.do(t, http.MethodGet, "/api/sessions", token, nil, nil)
	if sessions := itemsOf(t, sdata); len(sessions) != 0 {
		t.Fatalf("新企业不应看到其他企业会话: %v", sessions)
	}
	_, tdata := env.do(t, http.MethodGet, "/api/tenants", token, nil, nil)
	if tenants := itemsOf(t, tdata); len(tenants) != 1 || tenants[0]["id"] != tenantID {
		t.Fatalf("新企业只能看到自身: %v", tenants)
	}
	if resp, _ := env.do(t, http.MethodGet, "/api/sessions/sess_default", token, nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("新企业不应访问默认企业会话，实际 %d", resp.StatusCode)
	}

	// 用户名全局唯一。
	if resp, _ := env.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"companyName": "另一家企业", "username": "newowner", "password": "secret123",
	}, nil); resp.StatusCode != http.StatusConflict {
		t.Fatalf("重复用户名应返回 409，实际 %d", resp.StatusCode)
	}
	// 参数校验。
	if resp, _ := env.do(t, http.MethodPost, "/api/auth/register", "", map[string]any{
		"companyName": "短密码企业", "username": "shortpwd", "password": "123",
	}, nil); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("过短密码应返回 400，实际 %d", resp.StatusCode)
	}

	// 新账号可以正常登录。
	env.login(t, "newowner", "secret123")
}

func TestLogoutRevokesToken(t *testing.T) {
	env := newTestEnv(t)
	token := env.login(t, "admin", "admin123")

	if resp, data := env.do(t, http.MethodGet, "/api/auth/me", token, nil, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("查询当前用户失败: %d %v", resp.StatusCode, data)
	}
	if resp, _ := env.do(t, http.MethodPost, "/api/auth/logout", token, map[string]any{}, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("登出失败: %d", resp.StatusCode)
	}
	if resp, _ := env.do(t, http.MethodGet, "/api/auth/me", token, nil, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("登出后令牌应失效，实际 %d", resp.StatusCode)
	}
}

func TestTraceIDPropagationAndLogging(t *testing.T) {
	env := newTestEnv(t)

	resp, _ := env.do(t, http.MethodGet, "/api/health", "", nil, map[string]string{"X-Trace-ID": "trace-api-test-1"})
	if got := resp.Header.Get("X-Trace-ID"); got != "trace-api-test-1" {
		t.Fatalf("透传 traceId 失败，响应头为 %q", got)
	}
	if !strings.Contains(env.logs.String(), "traceId=trace-api-test-1") {
		t.Fatalf("日志中未包含 traceId，日志片段: %s", truncateLog(env.logs.String()))
	}

	resp, _ = env.do(t, http.MethodGet, "/api/health", "", nil, nil)
	if got := resp.Header.Get("X-Trace-ID"); !strings.HasPrefix(got, "tr_") {
		t.Fatalf("未透传时应自动生成 traceId，实际 %q", got)
	}
}

func truncateLog(s string) string {
	if len(s) > 800 {
		return s[len(s)-800:]
	}
	return s
}
