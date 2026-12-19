// Package qa 实现分层架构第二层：普通 QA 直接回复。
package qa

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

const (
	// DefaultThreshold 默认命中阈值。
	DefaultThreshold = 0.40
	// MinQueryTokens 过短问题不参与模糊匹配，避免误命中。
	MinQueryTokens = 2
)

type entry struct {
	qa       domain.QA
	tokens   []string
	norm     string
	charText string
}

// Matcher 基于词重合度的 QA 匹配器，可按需替换为向量召回。问答库按租户隔离缓存。
type Matcher struct {
	repo      port.QARepository
	versions  port.DataVersionReader
	threshold float64

	mu      sync.RWMutex
	entries map[string]cachedQA
	group   singleflight.Group
}

type cachedQA struct {
	version int64
	entries []entry
}

var _ port.QAMatcher = (*Matcher)(nil)

// NewMatcher 创建匹配器并加载当前租户的 QA 数据。
// versions 可选；提供后每次匹配都会校对数据版本，其他实例的写入同样能被感知。
func NewMatcher(ctx context.Context, repo port.QARepository, versions ...port.DataVersionReader) (*Matcher, error) {
	m := &Matcher{repo: repo, threshold: DefaultThreshold, entries: make(map[string]cachedQA)}
	if len(versions) > 0 {
		m.versions = versions[0]
	}
	if err := m.Reload(ctx); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Matcher) currentVersion(ctx context.Context) (int64, error) {
	if m.versions == nil {
		return 0, nil
	}
	versions, err := m.versions.Versions(ctx, "qa_pairs")
	if err != nil {
		return 0, err
	}
	return versions["qa_pairs"], nil
}

// Reload 重新加载当前租户的 QA 数据；并发调用会合并为一次加载。
func (m *Matcher) Reload(ctx context.Context) error {
	return m.group.Do("qa:"+tenantctx.ID(ctx), func() error { return m.reload(ctx) })
}

func (m *Matcher) reload(ctx context.Context) error {
	version, err := m.currentVersion(ctx)
	if err != nil {
		return err
	}
	list, err := m.repo.List(ctx)
	if err != nil {
		return err
	}
	entries := make([]entry, 0, len(list))
	for _, item := range list {
		if !item.Enabled {
			continue
		}
		entries = append(entries, entry{
			qa:       item,
			tokens:   textutil.Tokens(item.Question + " " + strings.Join(item.Tags, " ")),
			norm:     textutil.Normalize(item.Question),
			charText: item.Question + strings.Join(item.Tags, ""),
		})
	}
	m.mu.Lock()
	m.entries[tenantctx.ID(ctx)] = cachedQA{version: version, entries: entries}
	m.mu.Unlock()
	return nil
}

// Invalidate 丢弃指定租户的缓存，下一次匹配时重新加载。
func (m *Matcher) Invalidate(ctx context.Context) {
	m.mu.Lock()
	delete(m.entries, tenantctx.ID(ctx))
	m.mu.Unlock()
}

// entriesFor 返回当前租户的问答条目；未加载或其他实例已修改数据时重建缓存。
func (m *Matcher) entriesFor(ctx context.Context) ([]entry, error) {
	tid := tenantctx.ID(ctx)
	version, err := m.currentVersion(ctx)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	cached, ok := m.entries[tid]
	m.mu.RUnlock()
	if ok && cached.version == version {
		return cached.entries, nil
	}
	if err := m.Reload(ctx); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.entries[tid].entries, nil
}

// Match 返回最匹配的 QA。score 为 0 表示未命中。
func (m *Matcher) Match(ctx context.Context, query string) (*domain.QA, float64, error) {
	norm := textutil.Normalize(query)
	if norm == "" {
		return nil, 0, nil
	}
	queryTokens := textutil.Tokens(query)
	list, err := m.entriesFor(ctx)
	if err != nil {
		return nil, 0, err
	}

	var (
		best      *domain.QA
		bestScore float64
	)
	for i := range list {
		e := &list[i]
		score := 0.0
		if e.norm == norm {
			score = 1.0
		} else if len(queryTokens) < MinQueryTokens {
			continue
		} else {
			overlap := textutil.Overlap(queryTokens, e.tokens)
			jaccard := textutil.Jaccard(queryTokens, e.tokens)
			charCoverage := textutil.CharCoverage(query, e.charText)
			score = 0.35*overlap + 0.20*jaccard + 0.45*charCoverage
			// 少量优先级修正，避免多个相近问题时随写入顺序漂移。
			score += float64(e.qa.Priority) * 0.001
		}
		if score > bestScore {
			bestScore = score
			best = &e.qa
		}
	}
	if bestScore < m.threshold || best == nil {
		return nil, bestScore, nil
	}
	hit := *best
	return &hit, bestScore, nil
}
