package qa

import (
	"context"
	"testing"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

type memoryQARepo struct {
	items []domain.QA
}

func (r *memoryQARepo) List(context.Context) ([]domain.QA, error) { return r.items, nil }
func (r *memoryQARepo) Create(_ context.Context, item *domain.QA) error {
	r.items = append(r.items, *item)
	return nil
}
func (r *memoryQARepo) Delete(_ context.Context, id string) error {
	out := r.items[:0]
	for _, item := range r.items {
		if item.ID != id {
			out = append(out, item)
		}
	}
	r.items = out
	return nil
}
func (r *memoryQARepo) IncrementHit(context.Context, string) error { return nil }

func TestServiceWriteInvalidatesMatcherCache(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	repo := &memoryQARepo{}
	matcher, err := NewMatcher(ctx, repo)
	if err != nil {
		t.Fatalf("创建匹配器失败: %v", err)
	}
	if hit, _, _ := matcher.Match(ctx, "如何申请退款"); hit != nil {
		t.Fatalf("初始不应命中")
	}

	svc := NewService(repo, matcher)
	if err := svc.Create(ctx, &domain.QA{
		ID: "qa1", Question: "如何申请退款", Answer: "在订单页申请", Enabled: true, Priority: 1,
	}); err != nil {
		t.Fatalf("新增失败: %v", err)
	}
	hit, _, err := matcher.Match(ctx, "如何申请退款")
	if err != nil {
		t.Fatalf("匹配出错: %v", err)
	}
	if hit == nil || hit.ID != "qa1" {
		t.Fatalf("写入后无需手动刷新就应命中新问答，实际: %+v", hit)
	}
}
