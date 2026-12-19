package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestWritesWithoutTenantContextAreRejected(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "guard.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()

	now := time.Now()
	ws := &domain.Workspace{ID: "ws_no_tenant", Name: "无租户", CreatedAt: now, UpdatedAt: now}
	err = NewWorkspaceRepo(store).Create(ctx, ws)
	if err == nil {
		t.Fatalf("缺少租户上下文时写入应被拒绝")
	}
	if !strings.Contains(err.Error(), "tenant context required") {
		t.Fatalf("期望租户约束错误，实际: %v", err)
	}

	scoped := tenantctx.With(ctx, "tenant_test")
	if err := NewWorkspaceRepo(store).Create(scoped, ws); err != nil {
		t.Fatalf("显式设置租户后应可写入: %v", err)
	}
}
