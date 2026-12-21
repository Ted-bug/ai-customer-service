package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/ctxutil/authctx"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/auth"
)

const (
	loginMaxFailures   = 5
	loginFailureWindow = 15 * time.Minute
	registerMaxPerIP   = 10
	registerWindow     = time.Hour
)

type authHandlers struct {
	auth    *auth.Service
	tenants port.TenantRepository
	logger  *slog.Logger
	limiter *rateLimiter
}

func (s *authHandlers) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleMe)
}

type registerRequest struct {
	CompanyName string `json:"companyName"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

// handleRegister 注册企业管理员账号。注册成功即创建企业并初始化演示数据。
func (s *authHandlers) handleRegister(w http.ResponseWriter, r *http.Request) {
	limitKey := "register:" + clientIP(r)
	if blocked, retry := s.limiter.Exceeded(limitKey, registerMaxPerIP); blocked {
		writeTooManyRequests(w, retry, "注册过于频繁，请稍后再试")
		return
	}
	s.limiter.Add(limitKey, registerWindow)
	var req registerRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	result, err := s.auth.Register(r.Context(), auth.RegisterInput{
		CompanyName: req.CompanyName,
		Username:    req.Username,
		Password:    req.Password,
		DisplayName: req.DisplayName,
	})
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// handleLogin 校验账号密码并签发令牌。
func (s *authHandlers) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	limitKey := "login:" + clientIP(r) + "|" + strings.ToLower(strings.TrimSpace(req.Username))
	if blocked, retry := s.limiter.Exceeded(limitKey, loginMaxFailures); blocked {
		writeTooManyRequests(w, retry, "登录失败次数过多，请稍后再试")
		return
	}
	result, err := s.auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		var appErr *apperr.Error
		if errors.As(err, &appErr) && appErr.Kind == apperr.KindUnauthorized {
			s.limiter.Add(limitKey, loginFailureWindow)
		}
		writeError(w, r, s.logger, err)
		return
	}
	s.limiter.Reset(limitKey)
	httpx.WriteJSON(w, http.StatusOK, result)
}

// handleLogout 撤销当前请求使用的令牌。
func (s *authHandlers) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.Logout(r.Context(), authctx.TokenHash(r.Context())); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleMe 返回当前登录用户、所属企业与资源统计，用于前端恢复登录态。
func (s *authHandlers) handleMe(w http.ResponseWriter, r *http.Request) {
	user := authctx.UserFrom(r.Context())
	if user == nil {
		httpx.WriteError(w, http.StatusUnauthorized, "未登录")
		return
	}
	tenant, err := s.tenants.Get(r.Context(), user.TenantID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	stats, err := s.tenants.Stats(r.Context(), user.TenantID)
	if err != nil {
		trace.Logger(r.Context(), s.logger).Warn("统计企业资源失败", "tenantId", user.TenantID, "error", err)
	}
	tenant.Stats = &stats
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"user":   user,
		"tenant": tenant,
		"stats":  stats,
	})
}
