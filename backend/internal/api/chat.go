package api

import (
	"net/http"
	"strings"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/service/chat"
)

type chatRequest struct {
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

func (s *dialogueHandlers) handleChat(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var req chatRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "消息内容不能为空")
		return
	}
	// 事件与日志统一使用入口 traceId，便于前后端串联排查。
	traceID := trace.ID(r.Context())
	reqID := strings.TrimSpace(req.RequestID)
	if reqID == "" {
		reqID = traceID
	}
	release, ok := s.orchestrator.Reserve(session.ID)
	if !ok {
		writeError(w, r, s.logger, apperr.Conflictf("该会话正在生成回复，请稍后再试"))
		return
	}
	defer release()
	sse, err := httpx.NewSSEWriter(w)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}

	emitter := func(event string, data any) error {
		if event == domain.SSEEventSession || event == domain.SSEEventDone {
			if payload, ok := data.(map[string]any); ok {
				payload["traceId"] = traceID
			}
		}
		return sse.Send(event, data)
	}
	err = s.orchestrator.Chat(r.Context(), chat.Request{
		SessionID: session.ID,
		UserID:    session.UserID,
		Message:   req.Message,
		RequestID: reqID,
		Reserved:  true,
	}, emitter)
	if err != nil {
		trace.Logger(r.Context(), s.logger).Error("对话处理失败", "sessionId", session.ID, "error", err)
		_ = sse.Send(domain.SSEEventError, map[string]any{"message": err.Error()})
		_ = sse.Send(domain.SSEEventDone, map[string]any{"status": "error", "traceId": traceID})
	}
}

func (s *dialogueHandlers) handleCancel(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	cancelled := s.orchestrator.Cancel(session.ID)
	trace.Logger(r.Context(), s.logger).Info("请求中断生成",
		"sessionId", session.ID, "cancelled", cancelled)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"cancelled": cancelled})
}
