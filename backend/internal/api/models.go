package api

import (
	"log/slog"
	"net/http"

	"github.com/aics/ai-customer-service/internal/ai/agentrt"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/modelconfig"
	"github.com/aics/ai-customer-service/internal/pkg/httpx"
)

type modelHandlers struct {
	models  *modelconfig.Service
	runtime *agentrt.Runtime
	logger  *slog.Logger
}

func (s *modelHandlers) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/models", s.handleListModels)
	mux.HandleFunc("POST /api/models", s.handleCreateModel)
	mux.HandleFunc("POST /api/models/discover", s.handleDiscoverModels)
	mux.HandleFunc("POST /api/models/{id}/default", s.handleSetDefaultModel)
	mux.HandleFunc("DELETE /api/models/{id}", s.handleDeleteModel)
	mux.HandleFunc("GET /api/capabilities", s.handleCapabilities)
}

func (s *modelHandlers) handleListModels(w http.ResponseWriter, r *http.Request) {
	providers, list, err := s.models.List(r.Context())
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	if providers == nil {
		providers = []domain.ModelProvider{}
	}
	if list == nil {
		list = []domain.ModelConfig{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"providers": providers, "models": list})
}

func (s *modelHandlers) handleCreateModel(w http.ResponseWriter, r *http.Request) {
	var in modelconfig.CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := s.models.Create(r.Context(), in)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cfg)
}

func (s *modelHandlers) handleDiscoverModels(w http.ResponseWriter, r *http.Request) {
	var in modelconfig.DiscoverInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, total, err := s.models.Discover(r.Context(), in)
	if err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": created, "total": total})
}

func (s *modelHandlers) handleSetDefaultModel(w http.ResponseWriter, r *http.Request) {
	if err := s.models.SetDefault(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *modelHandlers) handleDeleteModel(w http.ResponseWriter, r *http.Request) {
	if err := s.models.Delete(r.Context(), r.PathValue("id")); err != nil {
		writeError(w, r, s.logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *modelHandlers) handleCapabilities(w http.ResponseWriter, _ *http.Request) {
	caps := domain.Capabilities{
		Tools:        s.runtime.Tools().List(),
		Skills:       s.runtime.Skills().List(),
		MCP:          s.runtime.MCP().List(),
		RerankModes:  domain.RerankModes(),
		RewriteModes: domain.RewriteModes(),
	}
	httpx.WriteJSON(w, http.StatusOK, caps)
}
