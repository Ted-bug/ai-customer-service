// Package rewrite 实现多轮 RAG 的查询改写，解决指代目标丢失问题。
package rewrite

import (
	"context"
	"strings"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ai/llm"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

// 改写模式。
const (
	ModeHeuristic = domain.RewriteModeHeuristic
	ModeLLM       = domain.RewriteModeLLM
	ModeNone      = domain.RewriteModeNone
)

// 触发改写的指代词。
var pronouns = []string{"它", "他", "她", "这个", "那个", "这些", "那些", "上面", "刚才", "之前", "该", "此", "这种", "那样", "还有吗", "那"}

// Rewriter 查询改写器，支持启发式与 LLM 两种模式。
type Rewriter struct {
	factory port.ModelFactory
}

var _ port.Rewriter = (*Rewriter)(nil)

// New 创建改写器。
func New(factory port.ModelFactory) *Rewriter {
	return &Rewriter{factory: factory}
}

// Rewrite 执行查询改写。
func (r *Rewriter) Rewrite(ctx context.Context, query string, history []domain.HistoryTurn, mode string, cfg domain.ModelConfig) (domain.RewriteResult, error) {
	query = strings.TrimSpace(query)
	switch mode {
	case ModeNone:
		return domain.RewriteResult{Query: query, Applied: false, Mode: ModeNone}, nil
	case ModeLLM:
		result, err := r.rewriteByLLM(ctx, query, history, cfg)
		if err == nil && strings.TrimSpace(result.Query) != "" {
			return result, nil
		}
		// LLM 不可用时降级为启发式。
		fallback := heuristicRewrite(query, history)
		fallback.Mode = ModeLLM
		fallback.Reason = "LLM 改写不可用，已降级为启发式改写"
		return fallback, nil
	default:
		result := heuristicRewrite(query, history)
		result.Mode = ModeHeuristic
		return result, nil
	}
}

func heuristicRewrite(query string, history []domain.HistoryTurn) domain.RewriteResult {
	if len(history) == 0 {
		return domain.RewriteResult{Query: query, Applied: false}
	}
	if !needRewrite(query) {
		return domain.RewriteResult{Query: query, Applied: false}
	}
	var prevUser string
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" && strings.TrimSpace(history[i].Content) != "" {
			prevUser = strings.TrimSpace(history[i].Content)
			break
		}
	}
	if prevUser == "" {
		return domain.RewriteResult{Query: query, Applied: false}
	}
	rewritten := textutil.Truncate(prevUser, 40) + " " + query
	return domain.RewriteResult{
		Query:   rewritten,
		Applied: true,
		Reason:  "检测到指代词，已拼接上一轮用户问题补全指代目标",
	}
}

func needRewrite(query string) bool {
	for _, p := range pronouns {
		if strings.Contains(query, p) {
			return true
		}
	}
	return false
}

func (r *Rewriter) rewriteByLLM(ctx context.Context, query string, history []domain.HistoryTurn, cfg domain.ModelConfig) (domain.RewriteResult, error) {
	model, err := r.factory.Create(ctx, cfg)
	if err != nil {
		return domain.RewriteResult{}, err
	}
	var b strings.Builder
	b.WriteString("对话历史：\n")
	for _, turn := range history {
		b.WriteString(turn.Role + ": " + textutil.Truncate(turn.Content, 120) + "\n")
	}
	b.WriteString("\n用户最新问题：")
	b.WriteString(query)
	b.WriteString("\n请把最新问题改写为不依赖上下文、语义完整、便于知识库检索的问题。只输出改写后的问句，不要解释。")
	out, err := llm.Complete(ctx, model,
		"你是客服系统的查询改写助手，擅长补全多轮对话中的指代与省略。",
		b.String(), 0.1)
	if err != nil {
		return domain.RewriteResult{}, err
	}
	out = strings.Trim(strings.TrimSpace(out), "\"'“”")
	if out == "" {
		return domain.RewriteResult{}, nil
	}
	return domain.RewriteResult{
		Query:   out,
		Applied: out != query,
		Reason:  "由 LLM 补全多轮上下文指代",
	}, nil
}
