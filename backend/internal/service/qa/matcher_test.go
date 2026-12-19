package qa

import (
	"context"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
)

type stubQARepo struct {
	items []domain.QA
}

func (s *stubQARepo) List(context.Context) ([]domain.QA, error) { return s.items, nil }
func (s *stubQARepo) Create(context.Context, *domain.QA) error  { return nil }
func (s *stubQARepo) Delete(context.Context, string) error      { return nil }
func (s *stubQARepo) IncrementHit(context.Context, string) error {
	return nil
}

func newRepo() *stubQARepo {
	return &stubQARepo{items: []domain.QA{
		{
			ID: "qa1", Question: "退款怎么申请？", Answer: "订单详情申请退款", Category: "售后",
			Tags: []string{"退款", "退货"}, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		},
		{
			ID: "qa2", Question: "多久能发货？", Answer: "24 小时内发货", Category: "物流",
			Tags: []string{"发货"}, Enabled: true, CreatedAt: time.Now(), UpdatedAt: time.Now(),
		},
	}}
}

func TestMatchExactQuestion(t *testing.T) {
	m, err := NewMatcher(context.Background(), newRepo())
	if err != nil {
		t.Fatalf("创建匹配器失败: %v", err)
	}
	item, score, err := m.Match(context.Background(), "退款怎么申请?")
	if err != nil {
		t.Fatalf("匹配失败: %v", err)
	}
	if item == nil || item.ID != "qa1" {
		t.Fatalf("未命中预期 QA，score=%v", score)
	}
	if score < 0.9 {
		t.Fatalf("完全一致时分数应接近 1，实际 %v", score)
	}
}

func TestMatchFuzzyQuestion(t *testing.T) {
	m, _ := NewMatcher(context.Background(), newRepo())
	item, _, err := m.Match(context.Background(), "退款申请流程是什么")
	if err != nil {
		t.Fatalf("匹配失败: %v", err)
	}
	if item == nil {
		t.Fatal("预期通过相似度命中退款 QA")
	}
}

func TestMatchMiss(t *testing.T) {
	m, _ := NewMatcher(context.Background(), newRepo())
	item, score, err := m.Match(context.Background(), "音箱连不上5G频段怎么办")
	if err != nil {
		t.Fatalf("匹配失败: %v", err)
	}
	if item != nil {
		t.Fatalf("不应命中 QA，实际 %s score=%v", item.ID, score)
	}
}
