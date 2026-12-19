// Package guard 实现分层架构第一层：敏感词拦截。
package guard

import (
	"context"
	"strings"
	"sync"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/singleflight"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/pkg/textutil"
)

// SensitiveGuard 基于敏感词库的拦截器，词库按租户隔离缓存。
type SensitiveGuard struct {
	repo     port.SensitiveRuleRepository
	versions port.DataVersionReader

	mu    sync.RWMutex
	rules map[string]cachedRules
	group singleflight.Group
}

type cachedRules struct {
	version int64
	rules   []domain.SensitiveRule
}

var _ port.Guard = (*SensitiveGuard)(nil)

// New 创建敏感词拦截器并加载当前租户词库。
// versions 可选；提供后每次检测都会校对数据版本，其他实例的写入同样能被感知。
func New(ctx context.Context, repo port.SensitiveRuleRepository, versions ...port.DataVersionReader) (*SensitiveGuard, error) {
	g := &SensitiveGuard{repo: repo, rules: make(map[string]cachedRules)}
	if len(versions) > 0 {
		g.versions = versions[0]
	}
	if err := g.Reload(ctx); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *SensitiveGuard) currentVersion(ctx context.Context) (int64, error) {
	if g.versions == nil {
		return 0, nil
	}
	versions, err := g.versions.Versions(ctx, "sensitive_rules")
	if err != nil {
		return 0, err
	}
	return versions["sensitive_rules"], nil
}

// Reload 重新加载当前租户的敏感词；并发调用会合并为一次加载。
func (g *SensitiveGuard) Reload(ctx context.Context) error {
	return g.group.Do("guard:"+tenantctx.ID(ctx), func() error { return g.reload(ctx) })
}

func (g *SensitiveGuard) reload(ctx context.Context) error {
	version, err := g.currentVersion(ctx)
	if err != nil {
		return err
	}
	rules, err := g.repo.ListEnabled(ctx)
	if err != nil {
		return err
	}
	g.mu.Lock()
	g.rules[tenantctx.ID(ctx)] = cachedRules{version: version, rules: rules}
	g.mu.Unlock()
	return nil
}

// Invalidate 丢弃指定租户的缓存，下一次检测时重新加载。
func (g *SensitiveGuard) Invalidate(ctx context.Context) {
	g.mu.Lock()
	delete(g.rules, tenantctx.ID(ctx))
	g.mu.Unlock()
}

// rulesFor 返回当前租户的词库；未加载或数据版本变化时重建。
// 检测采用失败关闭：没有可用缓存且加载失败时返回错误，由调用方中止本轮回答。
func (g *SensitiveGuard) rulesFor(ctx context.Context) ([]domain.SensitiveRule, error) {
	tid := tenantctx.ID(ctx)
	version, versionErr := g.currentVersion(ctx)
	g.mu.RLock()
	cached, ok := g.rules[tid]
	g.mu.RUnlock()
	if versionErr != nil {
		if ok {
			return cached.rules, nil
		}
		return nil, versionErr
	}
	if ok && cached.version == version {
		return cached.rules, nil
	}
	if err := g.Reload(ctx); err != nil {
		if ok {
			return cached.rules, nil
		}
		return nil, err
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.rules[tid].rules, nil
}

// Inspect 检测文本是否包含敏感词。命中即拦截，返回命中词与分类。
// 词库无法加载时返回错误，调用方必须中止本轮回答而不是放行。
func (g *SensitiveGuard) Inspect(ctx context.Context, text string) (domain.GuardResult, error) {
	normalized := textutil.Normalize(text)
	if normalized == "" {
		return domain.GuardResult{}, nil
	}
	rules, err := g.rulesFor(ctx)
	if err != nil {
		return domain.GuardResult{}, err
	}
	for _, rule := range rules {
		word := textutil.Normalize(rule.Word)
		if word == "" {
			continue
		}
		if strings.Contains(normalized, word) {
			return domain.GuardResult{Blocked: true, Word: rule.Word, Category: rule.Category}, nil
		}
	}
	return domain.GuardResult{}, nil
}

// SafeReply 生成拦截后的标准话术。
func SafeReply(result domain.GuardResult) string {
	category := "该内容"
	if result.Category != "" {
		category = result.Category
	}
	return "抱歉，你咨询的问题涉及「" + category + "」，不在我可以提供的服务范围内。" +
		"如果你有产品使用、订单售后等方面的问题，我很乐意继续为你服务。"
}
