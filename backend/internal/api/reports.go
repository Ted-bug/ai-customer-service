package api

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"

	"github.com/aics/ai-customer-service/internal/ctxutil/authctx"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
)

func (s *dialogueHandlers) handleGenerateReport(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	report, err := s.reportSvc.Generate(r.Context(), session)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	trace.Logger(r.Context(), s.logger).Info("生成会话报告",
		"sessionId", session.ID, "reportId", report.ID, "filename", report.Filename)
	// 同时在会话中留下报告卡片事件。
	sseEvent := &domain.Event{
		SessionID: session.ID,
		Channel:   domain.ChannelClient,
		Type:      domain.EventReport,
		Role:      "system",
		Content:   report.Title,
		Payload: map[string]any{
			"reportId": report.ID,
			"title":    report.Title,
			"filename": report.Filename,
			"url":      reportURL(report.Filename),
		},
	}
	_ = s.events.Append(r.Context(), sseEvent)
	report.URL = reportURL(report.Filename)
	httpx.WriteJSON(w, http.StatusOK, report)
}

func (s *dialogueHandlers) handleListReports(w http.ResponseWriter, r *http.Request) {
	session, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	list, err := s.reports.ListBySession(r.Context(), session.ID)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.Report{}
	}
	for i := range list {
		list[i].URL = reportURL(list[i].Filename)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

// handleDownloadReport 下载报告前校验报告与所属会话都归当前用户所有。
func (s *dialogueHandlers) handleDownloadReport(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("name")
	report, err := s.reports.GetByFilename(r.Context(), filename)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "报告不存在")
		return
	}
	if _, err := s.sessions.GetOwned(r.Context(), report.SessionID, authctx.UserID(r.Context())); err != nil {
		trace.Logger(r.Context(), s.logger).Warn("拦截越权下载报告",
			"filename", filename, "requestUserId", authctx.UserID(r.Context()))
		httpx.WriteError(w, http.StatusNotFound, "报告不存在")
		return
	}
	path, err := s.reportSvc.FilePath(r.Context(), filename)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := os.Stat(path); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "报告文件不存在")
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filepath.Base(path)+`"`)
	http.ServeFile(w, r, path)
}

// reportURL 生成报告下载地址。鉴权通过 Authorization 头完成，地址中不再携带租户参数。
func reportURL(filename string) string {
	return fmt.Sprintf("/api/files/reports/%s", url.PathEscape(filename))
}
