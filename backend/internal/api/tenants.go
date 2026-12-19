package api

import (
	"log/slog"
	"net/http"

	"github.com/aics/ai-customer-service/internal/ctxutil/authctx"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/service/tenancy"
)

type tenantHandlers struct {
	tenants *tenancy.Service
	logger  *slog.Logger
}

func (s *tenantHandlers) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tenants", s.handleListTenants)
	mux.HandleFunc("GET /api/tenants/{id}", s.handleGetTenant)
	mux.HandleFunc("PATCH /api/tenants/{id}", s.handleUpdateTenant)
}

// handleListTenants 只返回当前登录账号所属企业，客户端无法枚举其他企业。
func (s *tenantHandlers) handleListTenants(w http.ResponseWriter, r *http.Request) {
	tenant, err := s.tenants.Get(r.Context(), authctx.TenantID(r.Context()))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": []domain.Tenant{*tenant}})
}

// handleGetTenant 只允许查看自己所属企业。
func (s *tenantHandlers) handleGetTenant(w http.ResponseWriter, r *http.Request) {
	if !s.pathIsCurrentTenant(w, r) {
		return
	}
	tenant, err := s.tenants.Get(r.Context(), authctx.TenantID(r.Context()))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tenant)
}

// handleUpdateTenant 仅企业管理员可修改本企业信息。
func (s *tenantHandlers) handleUpdateTenant(w http.ResponseWriter, r *http.Request) {
	if !s.pathIsCurrentTenant(w, r) {
		return
	}
	if !authctx.IsOwner(r.Context()) {
		httpx.WriteError(w, http.StatusForbidden, "仅企业管理员可修改企业信息")
		return
	}
	var in tenancy.UpdateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	tenant, err := s.tenants.Update(r.Context(), authctx.TenantID(r.Context()), in)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	trace.Logger(r.Context(), s.logger).Info("更新企业信息",
		"tenantId", tenant.ID, "userId", authctx.UserID(r.Context()))
	httpx.WriteJSON(w, http.StatusOK, tenant)
}

// pathIsCurrentTenant 校验路径中的企业 ID 等于当前登录身份所属企业，否则按不存在处理。
func (s *tenantHandlers) pathIsCurrentTenant(w http.ResponseWriter, r *http.Request) bool {
	id := r.PathValue("id")
	if id == authctx.TenantID(r.Context()) {
		return true
	}
	trace.Logger(r.Context(), s.logger).Warn("拦截跨企业访问",
		"pathTenantId", id, "loginTenantId", authctx.TenantID(r.Context()),
		"userId", authctx.UserID(r.Context()))
	httpx.WriteError(w, http.StatusNotFound, "企业不存在")
	return false
}
