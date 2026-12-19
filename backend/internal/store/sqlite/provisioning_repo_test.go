package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
)

func TestProvisioningRepoPendingAndComplete(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "prov.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	tenants := NewTenantRepo(store)
	repo := NewProvisioningRepo(store)
	now := time.Now()
	for _, id := range []string{"t1", "t2"} {
		if err := tenants.Create(ctx, &domain.Tenant{ID: id, Name: id, Code: id, Status: domain.TenantActive, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatalf("创建企业失败: %v", err)
		}
	}
	pending, err := repo.ListPending(ctx)
	if err != nil || len(pending) != 2 {
		t.Fatalf("应有两家待初始化企业: %v %v", pending, err)
	}
	if err := repo.MarkCompleted(ctx, "t1"); err != nil {
		t.Fatalf("标记失败: %v", err)
	}
	done, err := repo.IsCompleted(ctx, "t1")
	if err != nil || !done {
		t.Fatalf("t1 应已完成: %v %v", done, err)
	}
	pending, err = repo.ListPending(ctx)
	if err != nil || len(pending) != 1 || pending[0] != "t2" {
		t.Fatalf("只应剩 t2 待初始化: %v %v", pending, err)
	}
}
