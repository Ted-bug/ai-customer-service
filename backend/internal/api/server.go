// Package api 提供 HTTP / SSE 接口层。
package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/aics/ai-customer-service/internal/ai/agentrt"
	"github.com/aics/ai-customer-service/internal/config"
	"github.com/aics/ai-customer-service/internal/ctxutil/authctx"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/auth"
	"github.com/aics/ai-customer-service/internal/service/chat"
	"github.com/aics/ai-customer-service/internal/service/guard"
	"github.com/aics/ai-customer-service/internal/service/modelconfig"
	"github.com/aics/ai-customer-service/internal/service/qa"
	"github.com/aics/ai-customer-service/internal/service/tenancy"
	"github.com/aics/ai-customer-service/internal/service/workspace"
)

// Server 只负责公共中间件、健康检查与静态资源，业务路由由各模块自行注册。
type Server struct {
	cfg        *config.Config
	logger     *slog.Logger
	auth       *auth.Service
	identity   *authHandlers
	tenants    *tenantHandlers
	dialogue   *dialogueHandlers
	models     *modelHandlers
	workspaces *workspaceHandlers
	knowledge  *knowledgeHandlers
	ready      func(context.Context) error
}

// Deps 是 HTTP 服务运行所需的依赖。
// 使用具名结构体装配，新增依赖时不必改动长长的位置参数列表。
type Deps struct {
	Tenants        port.TenantRepository
	TenantService  *tenancy.Service
	Auth           *auth.Service
	SessionService *chat.SessionService
	Events         port.EventRepository
	Workspaces     *workspace.Service
	ModelService   *modelconfig.Service
	QAService      *qa.Service
	GuardService   *guard.Service
	Knowledge      port.KnowledgeManager
	Reports        port.ReportRepository
	ReportSvc      port.ReportService
	Orchestrator   *chat.Orchestrator
	Runtime        *agentrt.Runtime
	// Ready 检查服务依赖是否就绪；为空时只返回健康状态。
	Ready func(context.Context) error
}

// NewServer 创建 HTTP 服务并组装各业务模块。
func NewServer(cfg *config.Config, logger *slog.Logger, deps Deps) *Server {
	return &Server{
		cfg:    cfg,
		logger: logger,
		auth:   deps.Auth,
		identity: &authHandlers{
			auth:    deps.Auth,
			tenants: deps.Tenants,
			logger:  logger,
			limiter: newRateLimiter(),
		},
		tenants: &tenantHandlers{
			tenants: deps.TenantService,
			logger:  logger,
		},
		dialogue: &dialogueHandlers{
			sessions:     deps.SessionService,
			events:       deps.Events,
			orchestrator: deps.Orchestrator,
			reports:      deps.Reports,
			reportSvc:    deps.ReportSvc,
			logger:       logger,
		},
		models: &modelHandlers{
			models:  deps.ModelService,
			runtime: deps.Runtime,
			logger:  logger,
		},
		workspaces: &workspaceHandlers{
			workspaces: deps.Workspaces,
			logger:     logger,
		},
		knowledge: &knowledgeHandlers{
			kb:           deps.Knowledge,
			qaService:    deps.QAService,
			guardService: deps.GuardService,
			logger:       logger,
		},
		ready: deps.Ready,
	}
}

// Handler 返回带中间件的路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/ready", s.handleReady)
	s.identity.registerRoutes(mux)
	s.tenants.registerRoutes(mux)
	s.dialogue.registerRoutes(mux)
	s.models.registerRoutes(mux)
	s.workspaces.registerRoutes(mux)
	s.knowledge.registerRoutes(mux)
	mux.Handle("/", s.staticHandler())

	handler := http.Handler(mux)
	handler = s.authResolver(handler)
	handler = httpx.Logging(s.logger, handler)
	handler = httpx.Recover(s.logger, handler)
	handler = httpx.Trace(handler)
	handler = httpx.CORS(s.cfg.CORSAllowOrigins, handler)
	return handler
}

// handleReady 返回服务就绪状态；依赖异常时返回 503。
func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if s.ready != nil {
		if err := s.ready(r.Context()); err != nil {
			trace.Logger(r.Context(), s.logger).Error("服务未就绪", "error", err)
			httpx.WriteError(w, http.StatusServiceUnavailable, "服务未就绪")
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

// publicAPIPaths 无需登录即可访问的接口。
var publicAPIPaths = map[string]struct{}{
	"/api/health":        {},
	"/api/ready":         {},
	"/api/auth/login":    {},
	"/api/auth/register": {},
}

// authResolver 校验 Bearer 令牌，并把登录用户与租户写进上下文。
// 租户由账号归属推导，客户端传入的 X-Tenant-ID 一律忽略。
func (s *Server) authResolver(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := publicAPIPaths[r.URL.Path]; ok {
			next.ServeHTTP(w, r)
			return
		}
		user, token, tenant, err := s.auth.Authenticate(r.Context(), bearerToken(r))
		if err != nil {
			s.writeAuthError(w, r, err)
			return
		}
		ctx := tenantctx.With(r.Context(), tenant.ID)
		ctx = authctx.With(ctx, user, token.TokenHash)
		trace.Logger(ctx, s.logger).Info("鉴权通过",
			"userId", user.ID, "tenantId", tenant.ID, "role", user.Role, "path", r.URL.Path)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// bearerToken 读取 Authorization: Bearer <token>。
func bearerToken(r *http.Request) string {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

// writeAuthError 输出鉴权失败响应，并记录带 traceId 的日志。
func (s *Server) writeAuthError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusUnauthorized
	message := "未登录或登录已过期，请重新登录"
	var appErr *apperr.Error
	if errors.As(err, &appErr) && appErr.Kind == apperr.KindForbidden {
		status = http.StatusForbidden
		message = appErr.Message
	}
	trace.Logger(r.Context(), s.logger).Warn("鉴权失败",
		"path", r.URL.Path, "status", status, "error", err)
	httpx.WriteJSON(w, status, httpx.ErrorResponse{Error: message, Code: "unauthorized"})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"app":    s.cfg.AppName,
	})
}

// staticHandler 托管前端构建产物，并支持 SPA 路由回退。
func (s *Server) staticHandler() http.Handler {
	dir := s.cfg.StaticDir
	fileServer := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("AI 客服后端已启动。\n前端开发模式请访问 http://localhost:5173 ，或先执行前端构建以由后端托管静态资源。\n"))
			return
		}
		if strings.Contains(r.URL.Path, "..") {
			http.NotFound(w, r)
			return
		}
		target := filepath.Join(dir, filepath.Clean(r.URL.Path))
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			fileServer.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
