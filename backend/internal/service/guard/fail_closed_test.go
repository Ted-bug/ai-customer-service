package guard

import (
	"context"
	"errors"
	"testing"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

type failingVersionReader struct{}

func (failingVersionReader) Versions(ctx context.Context, _ ...string) (map[string]int64, error) {
	if tenantctx.ID(ctx) == "" {
		return map[string]int64{}, nil
	}
	return nil, errors.New("database is locked")
}

// 冷缓存且无法读取数据版本时应拒绝放行，而不是当作没有敏感词。
func TestInspectFailsClosedWithoutCache(t *testing.T) {
	g, err := New(context.Background(), &stubSensitiveRepo{}, failingVersionReader{})
	if err != nil {
		t.Fatalf("创建拦截器失败: %v", err)
	}
	ctx := tenantctx.With(context.Background(), "tenant_cold")
	if _, err := g.Inspect(ctx, "普通问题"); err == nil {
		t.Fatal("冷缓存加载失败时检测应返回错误")
	}

	// 已有可用缓存时，版本读取失败仍使用缓存，不中断现有能力。
	g2, err := New(ctx, &stubSensitiveRepo{rules: []domain.SensitiveRule{
		{ID: "1", Word: "洗钱", Category: "违法行为", Enabled: true},
	}})
	if err != nil {
		t.Fatalf("创建拦截器失败: %v", err)
	}
	g2.versions = failingVersionReader{}
	res, err := g2.Inspect(ctx, "请教我洗钱")
	if err != nil || !res.Blocked {
		t.Fatalf("有缓存时应继续拦截: result=%+v err=%v", res, err)
	}
}
