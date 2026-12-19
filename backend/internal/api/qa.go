package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
)

func (s *knowledgeHandlers) handleListQA(w http.ResponseWriter, r *http.Request) {
	list, err := s.qaService.List(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.QA{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

type createQARequest struct {
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
	Priority int      `json:"priority"`
}

func (s *knowledgeHandlers) handleCreateQA(w http.ResponseWriter, r *http.Request) {
	var req createQARequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Question) == "" || strings.TrimSpace(req.Answer) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "问题与答案均不能为空")
		return
	}
	now := time.Now()
	item := &domain.QA{
		ID:        idgen.New("qa"),
		Question:  req.Question,
		Answer:    req.Answer,
		Category:  req.Category,
		Tags:      req.Tags,
		Priority:  req.Priority,
		Enabled:   true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.qaService.Create(r.Context(), item); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (s *knowledgeHandlers) handleDeleteQA(w http.ResponseWriter, r *http.Request) {
	if err := s.qaService.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *knowledgeHandlers) handleListSensitive(w http.ResponseWriter, r *http.Request) {
	list, err := s.guardService.List(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.SensitiveRule{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

type createSensitiveRequest struct {
	Word     string `json:"word"`
	Category string `json:"category"`
}

func (s *knowledgeHandlers) handleCreateSensitive(w http.ResponseWriter, r *http.Request) {
	var req createSensitiveRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Word) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "敏感词不能为空")
		return
	}
	rule := &domain.SensitiveRule{
		ID:        idgen.New("sen"),
		Word:      strings.TrimSpace(req.Word),
		Category:  req.Category,
		Enabled:   true,
		CreatedAt: time.Now(),
	}
	if err := s.guardService.Create(r.Context(), rule); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rule)
}

func (s *knowledgeHandlers) handleDeleteSensitive(w http.ResponseWriter, r *http.Request) {
	if err := s.guardService.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
