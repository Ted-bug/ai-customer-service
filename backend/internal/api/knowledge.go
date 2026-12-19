package api

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/guard"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/qa"
)

type knowledgeHandlers struct {
	kb           port.KnowledgeManager
	qaService    *qa.Service
	guardService *guard.Service
	logger       *slog.Logger
}

func (s *knowledgeHandlers) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/knowledge/bases", s.handleListKnowledgeBases)
	mux.HandleFunc("POST /api/knowledge/bases", s.handleCreateKnowledgeBase)
	mux.HandleFunc("DELETE /api/knowledge/bases/{id}", s.handleDeleteKnowledgeBase)
	mux.HandleFunc("GET /api/knowledge/bases/{id}/documents", s.handleListDocuments)
	mux.HandleFunc("POST /api/knowledge/bases/{id}/documents", s.handleCreateDocument)
	mux.HandleFunc("DELETE /api/knowledge/documents/{id}", s.handleDeleteDocument)
	mux.HandleFunc("POST /api/knowledge/search", s.handleSearchKnowledge)
	mux.HandleFunc("GET /api/qa", s.handleListQA)
	mux.HandleFunc("POST /api/qa", s.handleCreateQA)
	mux.HandleFunc("DELETE /api/qa/{id}", s.handleDeleteQA)
	mux.HandleFunc("GET /api/sensitive", s.handleListSensitive)
	mux.HandleFunc("POST /api/sensitive", s.handleCreateSensitive)
	mux.HandleFunc("DELETE /api/sensitive/{id}", s.handleDeleteSensitive)
}

func (s *knowledgeHandlers) handleListKnowledgeBases(w http.ResponseWriter, r *http.Request) {
	list, err := s.kb.ListBases(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.KnowledgeBase{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

type createKnowledgeBaseRequest struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Endpoint    string `json:"endpoint"`
	APIKey      string `json:"apiKey"`
}

func (s *knowledgeHandlers) handleCreateKnowledgeBase(w http.ResponseWriter, r *http.Request) {
	var req createKnowledgeBaseRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "知识库名称不能为空")
		return
	}
	kind := req.Kind
	if kind == "" {
		kind = domain.KnowledgeLocal
	}
	if kind == domain.KnowledgeExternal && strings.TrimSpace(req.Endpoint) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "第三方知识库需要填写检索接口地址")
		return
	}
	kb := &domain.KnowledgeBase{
		ID:          idgen.New("kb"),
		Name:        req.Name,
		Kind:        kind,
		Description: req.Description,
		Endpoint:    req.Endpoint,
		APIKey:      req.APIKey,
		CreatedAt:   time.Now(),
	}
	if err := s.kb.CreateBase(r.Context(), kb); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, kb)
}

func (s *knowledgeHandlers) handleDeleteKnowledgeBase(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.kb.DeleteBase(r.Context(), id); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *knowledgeHandlers) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	list, err := s.kb.ListDocuments(r.Context(), r.PathValue("id"))
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if list == nil {
		list = []domain.KnowledgeDocument{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": list})
}

type createDocumentRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Source  string `json:"source"`
}

func (s *knowledgeHandlers) handleCreateDocument(w http.ResponseWriter, r *http.Request) {
	kbID := r.PathValue("id")
	var req createDocumentRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Title) == "" {
		req.Title = "未命名文档"
	}
	doc := &domain.KnowledgeDocument{
		KBID:      kbID,
		Title:     req.Title,
		Content:   req.Content,
		Source:    req.Source,
		CreatedAt: time.Now(),
	}
	saved, err := s.kb.ImportDocument(r.Context(), doc)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, saved)
}

func (s *knowledgeHandlers) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	if err := s.kb.DeleteDocument(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type searchKnowledgeRequest struct {
	Query string   `json:"query"`
	KBIDs []string `json:"kbIds"`
	TopK  int      `json:"topK"`
}

func (s *knowledgeHandlers) handleSearchKnowledge(w http.ResponseWriter, r *http.Request) {
	var req searchKnowledgeRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Query) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "检索内容不能为空")
		return
	}
	if req.TopK <= 0 {
		req.TopK = 5
	}
	results, err := s.kb.Search(r.Context(), req.KBIDs, req.Query, req.TopK)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if results == nil {
		results = []domain.RetrievedChunk{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": results})
}
