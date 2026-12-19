// Package bootstrap 负责首次启动时的种子数据初始化。
package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/ai/agentrt"
	"github.com/aics/ai-customer-service/internal/config"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/guard"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/qa"
)

// Deps 种子初始化依赖。
type Deps struct {
	Config     *config.Config
	Logger     *slog.Logger
	QA         *qa.Service
	Guard      *guard.Service
	KB         port.KnowledgeManager
	Models     port.ModelRepository
	Workspaces port.WorkspaceRepository
	Tools      *agentrt.ToolRegistry
	Skills     *agentrt.SkillCatalog
}

// Seed 执行幂等的种子数据初始化。
func Seed(ctx context.Context, deps Deps) error {
	if err := seedSensitive(ctx, deps); err != nil {
		return err
	}
	if err := seedQA(ctx, deps); err != nil {
		return err
	}
	modelID, err := seedModels(ctx, deps)
	if err != nil {
		return err
	}
	kbID, err := seedKnowledge(ctx, deps)
	if err != nil {
		return err
	}
	if err := seedWorkspace(ctx, deps, modelID, kbID); err != nil {
		return err
	}
	return nil
}

func seedSensitive(ctx context.Context, deps Deps) error {
	existing, err := deps.Guard.List(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	path := filepath.Join(deps.Config.ConfigDir, "sensitive_words.txt")
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		word, category := line, "敏感内容"
		if parts := strings.SplitN(line, "|", 2); len(parts) == 2 {
			word = strings.TrimSpace(parts[0])
			category = strings.TrimSpace(parts[1])
		}
		if word == "" {
			continue
		}
		if err := deps.Guard.Create(ctx, &domain.SensitiveRule{
			ID:        idgen.New("sen"),
			Word:      word,
			Category:  category,
			Enabled:   true,
			CreatedAt: time.Now(),
		}); err != nil {
			return err
		}
	}
	deps.Logger.Info("已导入敏感词种子数据", "file", path)
	return nil
}

type seedQAItem struct {
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Category string   `json:"category"`
	Tags     []string `json:"tags"`
	Priority int      `json:"priority"`
}

func seedQA(ctx context.Context, deps Deps) error {
	existing, err := deps.QA.List(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	path := filepath.Join(deps.Config.ConfigDir, "faq", "qa.json")
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var items []seedQAItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("解析 QA 种子数据失败: %w", err)
	}
	for _, item := range items {
		now := time.Now()
		if err := deps.QA.Create(ctx, &domain.QA{
			ID:        idgen.New("qa"),
			Question:  item.Question,
			Answer:    item.Answer,
			Category:  item.Category,
			Tags:      item.Tags,
			Priority:  item.Priority,
			Enabled:   true,
			CreatedAt: now,
			UpdatedAt: now,
		}); err != nil {
			return err
		}
	}
	deps.Logger.Info("已导入 QA 种子数据", "count", len(items))
	return nil
}

func seedModels(ctx context.Context, deps Deps) (string, error) {
	existing, err := deps.Models.ListModels(ctx)
	if err != nil {
		return "", err
	}
	if len(existing) > 0 {
		for _, m := range existing {
			if m.IsDefault {
				return m.ID, nil
			}
		}
		return existing[0].ID, nil
	}
	now := time.Now()
	provider := &domain.ModelProvider{
		ID:        idgen.New("prov"),
		Name:      "内置演示平台",
		Kind:      domain.ModelKindMock,
		Remark:    "零密钥可用的本地演示模型",
		CreatedAt: now,
	}
	if err := deps.Models.CreateProvider(ctx, provider); err != nil {
		return "", err
	}
	modelCfg := &domain.ModelConfig{
		ID:          idgen.New("model"),
		ProviderID:  provider.ID,
		Provider:    provider.Name,
		Name:        "内置演示模型",
		Model:       "mock-chat",
		Kind:        domain.ModelKindMock,
		Temperature: 0.3,
		MaxTokens:   2048,
		IsDefault:   true,
		Source:      "seed",
		CreatedAt:   now,
	}
	if err := deps.Models.CreateModel(ctx, modelCfg); err != nil {
		return "", err
	}

	// 如配置了真实模型密钥，则额外播种一个 OpenAI 兼容模型并设为默认。
	if strings.TrimSpace(deps.Config.DefaultModelAPIKey) != "" {
		realProvider := &domain.ModelProvider{
			ID:        idgen.New("prov"),
			Name:      "环境变量模型平台",
			Kind:      domain.ModelKindOpenAI,
			BaseURL:   deps.Config.DefaultModelBaseURL,
			APIKey:    deps.Config.DefaultModelAPIKey,
			CreatedAt: now,
		}
		if err := deps.Models.CreateProvider(ctx, realProvider); err != nil {
			return "", err
		}
		realModel := &domain.ModelConfig{
			ID:          idgen.New("model"),
			ProviderID:  realProvider.ID,
			Provider:    realProvider.Name,
			Name:        deps.Config.DefaultModelName,
			Model:       deps.Config.DefaultModelName,
			Kind:        domain.ModelKindOpenAI,
			BaseURL:     deps.Config.DefaultModelBaseURL,
			APIKey:      deps.Config.DefaultModelAPIKey,
			Temperature: 0.3,
			MaxTokens:   2048,
			Source:      "env",
			CreatedAt:   now,
		}
		if err := deps.Models.CreateModel(ctx, realModel); err != nil {
			return "", err
		}
		if err := deps.Models.SetDefaultModel(ctx, realModel.ID); err != nil {
			return "", err
		}
		return realModel.ID, nil
	}
	return modelCfg.ID, nil
}

func seedKnowledge(ctx context.Context, deps Deps) (string, error) {
	bases, err := deps.KB.ListBases(ctx)
	if err != nil {
		return "", err
	}
	var baseID string
	if len(bases) == 0 {
		kb := &domain.KnowledgeBase{
			ID:          idgen.New("kb"),
			Name:        "云杉商城帮助中心",
			Kind:        domain.KnowledgeLocal,
			Description: "产品手册、售后政策与故障排查文档",
			CreatedAt:   time.Now(),
		}
		if err := deps.KB.CreateBase(ctx, kb); err != nil {
			return "", err
		}
		baseID = kb.ID
	} else {
		baseID = bases[0].ID
	}

	docs, err := deps.KB.ListDocuments(ctx, baseID)
	if err != nil {
		return "", err
	}
	if len(docs) > 0 {
		return baseID, nil
	}

	dir := filepath.Join(deps.Config.ConfigDir, "knowledge")
	entries, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return baseID, nil
		}
		return "", err
	}
	imported := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return "", err
		}
		title := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		doc := &domain.KnowledgeDocument{
			KBID:      baseID,
			Title:     title,
			Source:    entry.Name(),
			Content:   string(raw),
			CreatedAt: time.Now(),
		}
		if _, err := deps.KB.ImportDocument(ctx, doc); err != nil {
			return "", fmt.Errorf("导入知识文档 %s 失败: %w", entry.Name(), err)
		}
		imported++
	}
	deps.Logger.Info("已导入知识库文档", "count", imported, "kbId", baseID)
	return baseID, nil
}

func seedWorkspace(ctx context.Context, deps Deps, modelID, kbID string) error {
	existing, err := deps.Workspaces.List(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	var skillNames []string
	for _, item := range deps.Skills.List() {
		skillNames = append(skillNames, item.Name)
	}
	now := time.Now()
	ws := domain.NewWorkspace()
	ws.ID = idgen.New("ws")
	ws.Name = "默认客服工作区"
	ws.Description = "内置演示工作区，可直接体验分层回复与 RAG 检索。"
	ws.SystemPrompt = "面向云杉商城用户，语气亲切、专业，优先解决用户的实际问题。涉及退款、物流、保修时以知识库条款为准。"
	ws.ModelConfigID = modelID
	ws.KnowledgeBaseIDs = []string{kbID}
	ws.EnabledTools = deps.Tools.DefaultNames()
	ws.EnabledSkills = skillNames
	ws.CreatedAt = now
	ws.UpdatedAt = now
	if err := deps.Workspaces.Create(ctx, &ws); err != nil {
		return err
	}
	deps.Logger.Info("已创建默认工作区", "workspaceId", ws.ID)
	return nil
}
