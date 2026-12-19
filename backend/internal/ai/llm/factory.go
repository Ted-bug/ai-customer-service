// Package llm 提供模型接入工厂与通用调用工具。
// 业务层通过 port.ModelFactory 依赖此能力，可替换为任意模型供应商。
package llm

import (
	"context"
	"fmt"

	"github.com/aics/ai-customer-service/internal/config"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/port"
	"trpc.group/trpc-go/trpc-agent-go/model"
	"trpc.group/trpc-go/trpc-agent-go/model/openai"
)

// Factory 模型工厂。
type Factory struct {
	cfg *config.Config
}

var _ port.ModelFactory = (*Factory)(nil)

// NewFactory 创建模型工厂。
func NewFactory(cfg *config.Config) *Factory { return &Factory{cfg: cfg} }

// Create 依据模型配置创建模型实例。
func (f *Factory) Create(_ context.Context, cfg domain.ModelConfig) (model.Model, error) {
	kind := cfg.Kind
	if kind == "" {
		kind = domain.ModelKindOpenAI
	}
	switch kind {
	case domain.ModelKindMock:
		return NewMockModel(cfg.Model, f.cfg.StreamChunkDelayMS), nil
	case domain.ModelKindOpenAI:
		var opts []openai.Option
		if cfg.BaseURL != "" {
			opts = append(opts, openai.WithBaseURL(cfg.BaseURL))
		}
		if cfg.APIKey != "" {
			opts = append(opts, openai.WithAPIKey(cfg.APIKey))
		}
		name := cfg.Model
		if name == "" {
			return nil, fmt.Errorf("模型名称不能为空")
		}
		return openai.New(name, opts...), nil
	default:
		return nil, fmt.Errorf("暂不支持的模型类型: %s", kind)
	}
}
