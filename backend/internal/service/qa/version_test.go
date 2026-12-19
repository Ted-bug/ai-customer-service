package qa_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/qa"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

// TestCacheSeesWriteFromAnotherInstance 模拟两个实例共享存储：
// 实例 A 已缓存空问答库，实例 B 写入后，A 无需收到进程内通知也能在下一次匹配时看到新数据。
func TestCacheSeesWriteFromAnotherInstance(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "version.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()

	repo := sqlite.NewQARepo(store)
	versions := sqlite.NewVersionRepo(store)
	matcherA, err := qa.NewMatcher(ctx, repo, versions)
	if err != nil {
		t.Fatalf("创建实例 A 匹配器失败: %v", err)
	}
	matcherB, err := qa.NewMatcher(ctx, repo, versions)
	if err != nil {
		t.Fatalf("创建实例 B 匹配器失败: %v", err)
	}

	// A 先读取并缓存空列表。
	if hit, _, err := matcherA.Match(ctx, "如何申请退款"); err != nil || hit != nil {
		t.Fatalf("初始应为未命中: hit=%v err=%v", hit, err)
	}

	// B 通过自己的服务写入，只会失效 B 的本地缓存。
	svcB := qa.NewService(repo, matcherB)
	if err := svcB.Create(ctx, &domain.QA{
		ID: "qa_cross", Question: "如何申请退款", Answer: "在订单页申请", Enabled: true,
	}); err != nil {
		t.Fatalf("实例 B 写入失败: %v", err)
	}

	// A 的缓存版本落后，应自动重建并命中。
	hit, _, err := matcherA.Match(ctx, "如何申请退款")
	if err != nil {
		t.Fatalf("实例 A 匹配失败: %v", err)
	}
	if hit == nil || hit.ID != "qa_cross" {
		t.Fatalf("实例 A 应感知到版本变化并命中新问答，实际: %+v", hit)
	}
}
