package guard

import (
	"context"
	"testing"

	"github.com/aics/ai-customer-service/internal/domain"
)

type stubSensitiveRepo struct {
	rules []domain.SensitiveRule
}

func (s *stubSensitiveRepo) List(context.Context) ([]domain.SensitiveRule, error) {
	return s.rules, nil
}

func (s *stubSensitiveRepo) ListEnabled(context.Context) ([]domain.SensitiveRule, error) {
	return s.rules, nil
}

func (s *stubSensitiveRepo) Create(context.Context, *domain.SensitiveRule) error { return nil }
func (s *stubSensitiveRepo) Delete(context.Context, string) error                { return nil }

func TestInspectBlocksSensitiveWords(t *testing.T) {
	g, err := New(context.Background(), &stubSensitiveRepo{rules: []domain.SensitiveRule{
		{ID: "1", Word: "制作炸弹", Category: "危险行为", Enabled: true},
	}})
	if err != nil {
		t.Fatalf("创建拦截器失败: %v", err)
	}
	result, err := g.Inspect(context.Background(), "请教我 制作 炸弹 的方法")
	if err != nil {
		t.Fatalf("检测失败: %v", err)
	}
	if !result.Blocked {
		t.Fatal("预期命中敏感词")
	}
	if result.Category != "危险行为" {
		t.Fatalf("分类不正确: %s", result.Category)
	}
}

func TestInspectAllowsNormalQuestion(t *testing.T) {
	g, err := New(context.Background(), &stubSensitiveRepo{rules: []domain.SensitiveRule{
		{ID: "1", Word: "洗钱", Category: "违法行为", Enabled: true},
	}})
	if err != nil {
		t.Fatalf("创建拦截器失败: %v", err)
	}
	if res, err := g.Inspect(context.Background(), "我的订单什么时候发货？"); err != nil || res.Blocked {
		t.Fatal("普通问题不应被拦截")
	}
}
