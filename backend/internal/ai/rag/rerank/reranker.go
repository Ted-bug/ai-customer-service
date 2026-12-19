// Package rerank 实现 RAG 重排，支持无重排、关键词重排与 LLM 重排。
package rerank

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ai/llm"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

// 重排模式。
const (
	ModeNone    = domain.RerankModeNone
	ModeKeyword = domain.RerankModeKeyword
	ModeLLM     = domain.RerankModeLLM
)

// Manager 重排器管理，按模式返回实现。
type Manager struct {
	factory port.ModelFactory
}

// NewManager 创建重排管理器。
func NewManager(factory port.ModelFactory) *Manager {
	return &Manager{factory: factory}
}

// Get 返回指定模式的重排器，未知模式回退为关键词重排。
func (m *Manager) Get(mode string) port.Reranker {
	switch mode {
	case ModeNone:
		return NoneReranker{}
	case ModeLLM:
		return &LLMReranker{factory: m.factory, fallback: KeywordReranker{}}
	default:
		return KeywordReranker{}
	}
}

// NoneReranker 不重排。
type NoneReranker struct{}

// Name 返回名称。
func (NoneReranker) Name() string { return ModeNone }

// Rerank 原样返回。
func (NoneReranker) Rerank(_ context.Context, _ string, items []domain.RetrievedChunk, _ domain.ModelConfig) ([]domain.RetrievedChunk, error) {
	return items, nil
}

// KeywordReranker 关键词覆盖度重排，离线可用且无额外模型成本。
type KeywordReranker struct{}

// Name 返回名称。
func (KeywordReranker) Name() string { return ModeKeyword }

// Rerank 按问题词覆盖率重新打分。
func (KeywordReranker) Rerank(_ context.Context, query string, items []domain.RetrievedChunk, _ domain.ModelConfig) ([]domain.RetrievedChunk, error) {
	qTokens := textutil.Tokens(query)
	out := make([]domain.RetrievedChunk, len(items))
	copy(out, items)
	for i := range out {
		tokens := textutil.Tokens(out[i].Title + " " + out[i].Content)
		overlap := textutil.Overlap(qTokens, tokens)
		jaccard := textutil.Jaccard(qTokens, tokens)
		score := 0.55*out[i].Score + 0.35*overlap + 0.10*jaccard
		out[i].RerankScore = score
		out[i].Score = score
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Score > out[b].Score })
	return out, nil
}

// LLMReranker 使用大模型对候选片段打分，失败时降级为关键词重排。
type LLMReranker struct {
	factory  port.ModelFactory
	fallback port.Reranker
}

// Name 返回名称。
func (LLMReranker) Name() string { return ModeLLM }

var jsonArrayPattern = regexp.MustCompile(`\[[\s\S]*?\]`)

// Rerank 调用模型输出相关度分数。
func (r *LLMReranker) Rerank(ctx context.Context, query string, items []domain.RetrievedChunk, cfg domain.ModelConfig) ([]domain.RetrievedChunk, error) {
	if len(items) <= 1 {
		return items, nil
	}
	model, err := r.factory.Create(ctx, cfg)
	if err != nil {
		return r.fallback.Rerank(ctx, query, items, cfg)
	}
	var b strings.Builder
	b.WriteString("用户问题：")
	b.WriteString(query)
	b.WriteString("\n\n候选知识片段：\n")
	for i, item := range items {
		b.WriteString(fmt.Sprintf("[%d] %s\n%s\n\n", i, item.Title, textutil.Truncate(item.Content, 240)))
	}
	b.WriteString("请为每个片段给出与问题的相关度分数（0-1，保留两位小数），仅输出 JSON 数组，例如 [0.92, 0.31]。")
	out, err := llm.Complete(ctx, model,
		"你是 RAG 检索结果重排器，只输出 JSON 数组，不要输出其他内容。", b.String(), 0)
	if err != nil {
		return r.fallback.Rerank(ctx, query, items, cfg)
	}
	raw := jsonArrayPattern.FindString(out)
	if raw == "" {
		return r.fallback.Rerank(ctx, query, items, cfg)
	}
	var scores []float64
	if err := json.Unmarshal([]byte(raw), &scores); err != nil || len(scores) != len(items) {
		return r.fallback.Rerank(ctx, query, items, cfg)
	}
	result := make([]domain.RetrievedChunk, len(items))
	copy(result, items)
	for i := range result {
		score := clamp(scores[i], 0, 1)
		result[i].RerankScore = score
		result[i].Score = 0.7*score + 0.3*result[i].Score
	}
	sort.SliceStable(result, func(a, b int) bool { return result[a].Score > result[b].Score })
	return result, nil
}

func clamp(v, min, max float64) float64 {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
