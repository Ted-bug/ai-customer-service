// Package modelconfig 管理模型平台与模型配置的创建、发现和默认项。
package modelconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
)

// Service 模型配置服务。
type Service struct {
	repo       port.ModelRepository
	workspaces port.WorkspaceRepository
	client     *http.Client
}

// NewService 创建模型配置服务。
func NewService(repo port.ModelRepository) *Service {
	return &Service{repo: repo, client: &http.Client{Timeout: 20 * time.Second}}
}

// SetWorkspaces 注入工作区仓储，用于删除模型前检查引用。
func (s *Service) SetWorkspaces(repo port.WorkspaceRepository) {
	s.workspaces = repo
}

// CreateInput 手动接入模型的输入。
type CreateInput struct {
	ProviderName string   `json:"providerName"`
	Kind         string   `json:"kind"`
	BaseURL      string   `json:"baseUrl"`
	APIKey       string   `json:"apiKey"`
	Model        string   `json:"model"`
	Name         string   `json:"name"`
	Temperature  *float64 `json:"temperature"`
	MaxTokens    *int     `json:"maxTokens"`
	IsDefault    bool     `json:"isDefault"`
}

// DiscoverInput 从 OpenAI 兼容平台发现模型的输入。
type DiscoverInput struct {
	ProviderName string `json:"providerName"`
	BaseURL      string `json:"baseUrl"`
	APIKey       string `json:"apiKey"`
}

// List 返回当前租户的平台与模型配置。
func (s *Service) List(ctx context.Context) ([]domain.ModelProvider, []domain.ModelConfig, error) {
	providers, err := s.repo.ListProviders(ctx)
	if err != nil {
		return nil, nil, err
	}
	for i := range providers {
		providers[i].HasAPIKey = providers[i].APIKey != ""
		providers[i].APIKey = ""
	}
	models, err := s.repo.ListModels(ctx)
	if err != nil {
		return nil, nil, err
	}
	for i := range models {
		models[i].HasAPIKey = models[i].APIKey != ""
		models[i].APIKey = ""
	}
	return providers, models, nil
}

// Create 手动接入一个模型配置。
func (s *Service) Create(ctx context.Context, in CreateInput) (*domain.ModelConfig, error) {
	if strings.TrimSpace(in.Model) == "" {
		return nil, apperr.Invalidf("模型标识不能为空")
	}
	kind := in.Kind
	if kind == "" {
		kind = domain.ModelKindOpenAI
	}
	providerName := in.ProviderName
	if providerName == "" {
		providerName = "自定义平台"
	}
	providerID, err := s.ensureProvider(ctx, providerName, kind, in.BaseURL, in.APIKey)
	if err != nil {
		return nil, err
	}
	maxTokens := 2048
	if in.MaxTokens != nil {
		if *in.MaxTokens <= 0 {
			return nil, apperr.Invalidf("最大输出 Token 必须大于 0")
		}
		maxTokens = *in.MaxTokens
	}
	temperature := 0.3
	if in.Temperature != nil {
		if *in.Temperature < 0 || *in.Temperature > 2 {
			return nil, apperr.Invalidf("温度必须在 0 到 2 之间")
		}
		temperature = *in.Temperature
	}
	name := in.Name
	if name == "" {
		name = in.Model
	}
	cfg := &domain.ModelConfig{
		ID:          idgen.New("model"),
		ProviderID:  providerID,
		Provider:    providerName,
		Name:        name,
		Model:       in.Model,
		Kind:        kind,
		BaseURL:     in.BaseURL,
		APIKey:      in.APIKey,
		Temperature: temperature,
		MaxTokens:   maxTokens,
		IsDefault:   in.IsDefault,
		Source:      "manual",
		CreatedAt:   time.Now(),
	}
	if err := s.repo.CreateModel(ctx, cfg); err != nil {
		return nil, err
	}
	if in.IsDefault {
		if err := s.repo.SetDefaultModel(ctx, cfg.ID); err != nil {
			return nil, err
		}
	}
	cfg.HasAPIKey = cfg.APIKey != ""
	cfg.APIKey = ""
	return cfg, nil
}

type openAIModelsResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

// Discover 从平台拉取模型列表并导入尚未存在的模型。
func (s *Service) Discover(ctx context.Context, in DiscoverInput) ([]domain.ModelConfig, int, error) {
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	if base == "" {
		return nil, 0, apperr.Invalidf("平台地址不能为空")
	}
	ids, err := s.fetchModelIDs(ctx, base, in.APIKey)
	if err != nil {
		return nil, 0, apperr.Upstreamf(err, "%v", err)
	}
	providerName := in.ProviderName
	if providerName == "" {
		providerName = "平台批量接入"
	}
	providerID, err := s.ensureProvider(ctx, providerName, domain.ModelKindOpenAI, base, in.APIKey)
	if err != nil {
		return nil, 0, err
	}
	existing, err := s.repo.ListModels(ctx)
	if err != nil {
		return nil, 0, err
	}
	exists := make(map[string]struct{}, len(existing))
	hasDefault := false
	for _, m := range existing {
		exists[m.Model+"@"+m.BaseURL] = struct{}{}
		if m.IsDefault {
			hasDefault = true
		}
	}
	created := make([]domain.ModelConfig, 0, len(ids))
	for _, id := range ids {
		if _, ok := exists[id+"@"+base]; ok {
			continue
		}
		cfg := &domain.ModelConfig{
			ID:          idgen.New("model"),
			ProviderID:  providerID,
			Provider:    providerName,
			Name:        id,
			Model:       id,
			Kind:        domain.ModelKindOpenAI,
			BaseURL:     base,
			APIKey:      in.APIKey,
			Temperature: domain.DefaultWorkspaceTemperature,
			MaxTokens:   domain.DefaultWorkspaceMaxTokens,
			Source:      "discover",
			CreatedAt:   time.Now(),
		}
		if err := s.repo.CreateModel(ctx, cfg); err != nil {
			continue
		}
		cfg.HasAPIKey = cfg.APIKey != ""
		cfg.APIKey = ""
		created = append(created, *cfg)
	}
	if !hasDefault && len(created) > 0 {
		if err := s.repo.SetDefaultModel(ctx, created[0].ID); err != nil {
			return created, len(ids), fmt.Errorf("设置默认模型失败: %w", err)
		}
		created[0].IsDefault = true
	}
	return created, len(ids), nil
}

// SetDefault 将指定模型设为默认，模型不存在时返回业务错误。
func (s *Service) SetDefault(ctx context.Context, id string) error {
	if _, err := s.repo.GetModel(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return apperr.NotFoundf("模型配置不存在")
		}
		return err
	}
	return s.repo.SetDefaultModel(ctx, id)
}

// Delete 删除指定模型，模型不存在时返回业务错误。
func (s *Service) Delete(ctx context.Context, id string) error {
	if _, err := s.repo.GetModel(ctx, id); err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return apperr.NotFoundf("模型配置不存在")
		}
		return err
	}
	if s.workspaces != nil {
		list, err := s.workspaces.List(ctx)
		if err != nil {
			return err
		}
		for _, ws := range list {
			if ws.ModelConfigID == id {
				return apperr.Conflictf("模型仍被工作区「%s」使用，请先调整工作区配置", ws.Name)
			}
		}
	}
	return s.repo.DeleteModel(ctx, id)
}

func (s *Service) fetchModelIDs(ctx context.Context, base, apiKey string) ([]string, error) {
	candidates := []string{base + "/models"}
	if !strings.HasSuffix(base, "/v1") {
		candidates = append(candidates, base+"/v1/models")
	}
	var lastErr error
	for _, target := range candidates {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			lastErr = err
			continue
		}
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		resp, err := s.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		var parsed openAIModelsResponse
		decErr := json.NewDecoder(resp.Body).Decode(&parsed)
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("平台返回状态码 %d，请检查地址与密钥", resp.StatusCode)
			continue
		}
		if decErr != nil {
			lastErr = fmt.Errorf("解析模型列表失败: %w", decErr)
			continue
		}
		ids := make([]string, 0, len(parsed.Data))
		for _, item := range parsed.Data {
			if strings.TrimSpace(item.ID) != "" {
				ids = append(ids, item.ID)
			}
		}
		if len(ids) == 0 {
			lastErr = fmt.Errorf("平台未返回任何模型")
			continue
		}
		return ids, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("无法连接模型平台")
	}
	return nil, fmt.Errorf("获取模型列表失败: %w", lastErr)
}

func (s *Service) ensureProvider(ctx context.Context, name, kind, baseURL, apiKey string) (string, error) {
	providers, err := s.repo.ListProviders(ctx)
	if err != nil {
		return "", err
	}
	for i := range providers {
		if providers[i].Name == name && providers[i].BaseURL == baseURL {
			return providers[i].ID, nil
		}
	}
	provider := &domain.ModelProvider{
		ID:        idgen.New("prov"),
		Name:      name,
		Kind:      kind,
		BaseURL:   baseURL,
		APIKey:    apiKey,
		CreatedAt: time.Now(),
	}
	if err := s.repo.CreateProvider(ctx, provider); err != nil {
		return "", err
	}
	return provider.ID, nil
}
