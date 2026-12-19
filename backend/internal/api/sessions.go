package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/aics/ai-customer-service/internal/ctxutil/authctx"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/chat"
)

type dialogueHandlers struct {
	sessions     *chat.SessionService
	events       port.EventRepository
	orchestrator *chat.Orchestrator
	reports      port.ReportRepository
	reportSvc    port.ReportService
	logger       *slog.Logger
}

func (s *dialogueHandlers) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions", s.handleListSessions)
	mux.HandleFunc("POST /api/sessions", s.handleCreateSession)
	mux.HandleFunc("GET /api/sessions/{id}", s.handleGetSession)
	mux.HandleFunc("PATCH /api/sessions/{id}", s.handleUpdateSession)
	mux.HandleFunc("DELETE /api/sessions/{id}", s.handleDeleteSession)
	mux.HandleFunc("GET /api/sessions/{id}/messages", s.handleSessionMessages)
	mux.HandleFunc("GET /api/sessions/{id}/events", s.handleSessionEvents)
	mux.HandleFunc("POST /api/sessions/{id}/chat", s.handleChat)
	mux.HandleFunc("POST /api/sessions/{id}/cancel", s.handleCancel)
	mux.HandleFunc("POST /api/sessions/{id}/report", s.handleGenerateReport)
	mux.HandleFunc("GET /api/sessions/{id}/reports", s.handleListReports)
	mux.HandleFunc("GET /api/files/reports/{name}", s.handleDownloadReport)
}

type createSessionRequest struct {
	Title         string `json:"title"`
	WorkspaceID   string `json:"workspaceId"`
	ModelConfigID string `json:"modelConfigId"`
}

func (s *dialogueHandlers) handleListSessions(w http.ResponseWriter, r *http.Request) {
	// 只返回当前登录用户自己的会话，不接受客户端传入用户标识。
	list, err := s.sessions.List(r.Context(), authctx.UserID(r.Context()))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.Session{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *dialogueHandlers) handleCreateSession(w http.ResponseWriter, r *http.Request) {
	var req createSessionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil && !strings.Contains(err.Error(), "EOF") {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	session, err := s.sessions.Create(r.Context(), authctx.UserID(r.Context()), chat.CreateInput{
		Title:         req.Title,
		WorkspaceID:   req.WorkspaceID,
		ModelConfigID: req.ModelConfigID,
	})
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

// requireSession 校验会话存在且属于当前登录用户。
// 越权访问统一返回 404，避免泄露其他用户/企业的会话是否存在。
func (s *dialogueHandlers) requireSession(w http.ResponseWriter, r *http.Request) (*domain.Session, bool) {
	session, err := s.sessions.GetOwned(r.Context(), r.PathValue("id"), authctx.UserID(r.Context()))
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "会话不存在")
			return nil, false
		}
		writeError(w, r, s.logger, err)
		return nil, false
	}
	return session, true
}

func (s *dialogueHandlers) handleGetSession(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

type updateSessionRequest struct {
	Title         *string `json:"title"`
	WorkspaceID   *string `json:"workspaceId"`
	ModelConfigID *string `json:"modelConfigId"`
	Status        *string `json:"status"`
}

func (s *dialogueHandlers) handleUpdateSession(w http.ResponseWriter, r *http.Request) {
	var req updateSessionRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	session, err := s.sessions.UpdateOwned(r.Context(), r.PathValue("id"), authctx.UserID(r.Context()), chat.UpdateInput{
		Title:         req.Title,
		WorkspaceID:   req.WorkspaceID,
		ModelConfigID: req.ModelConfigID,
		Status:        req.Status,
	})
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "会话不存在")
			return
		}
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, session)
}

func (s *dialogueHandlers) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.sessions.DeleteOwned(r.Context(), id, authctx.UserID(r.Context())); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "会话不存在")
			return
		}
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *dialogueHandlers) handleSessionMessages(w http.ResponseWriter, r *http.Request) {
	list, err := s.sessions.MessagesOwned(r.Context(), r.PathValue("id"), authctx.UserID(r.Context()))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.Event{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *dialogueHandlers) handleSessionEvents(w http.ResponseWriter, r *http.Request) {
	channel := r.URL.Query().Get("channel")
	if channel != "" && channel != domain.ChannelClient && channel != domain.ChannelFramework {
		httpx.WriteError(w, http.StatusBadRequest, "channel 仅支持 client 或 framework")
		return
	}
	limit := 500
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			limit = n
		}
	}
	list, err := s.sessions.EventsOwned(r.Context(), r.PathValue("id"), authctx.UserID(r.Context()), channel, limit)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.Event{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}
