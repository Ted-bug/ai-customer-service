package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestCreateWithOwnerRollsBackTenantWhenUserFails(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := Open(ctx, filepath.Join(t.TempDir(), "register.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()

	users := NewUserRepo(store)
	tenants := NewTenantRepo(store)
	now := time.Now()
	existing := &domain.User{
		ID: "u1", TenantID: "tenant_test", Username: "alice", PasswordHash: "x",
		DisplayName: "Alice", Role: domain.RoleOwner, Status: domain.UserActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := users.Create(ctx, existing); err != nil {
		t.Fatalf("准备已有用户失败: %v", err)
	}

	tenant := &domain.Tenant{ID: "t_rollback", Name: "回滚企业", Code: "ROLLBACK", Status: domain.TenantActive, CreatedAt: now, UpdatedAt: now}
	owner := &domain.User{
		ID: "u2", TenantID: tenant.ID, Username: "alice", PasswordHash: "y",
		DisplayName: "Alice 2", Role: domain.RoleOwner, Status: domain.UserActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := tenants.CreateWithOwner(ctx, tenant, owner); err == nil {
		t.Fatal("用户名冲突时注册应失败")
	}
	if _, err := tenants.Get(ctx, tenant.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("企业应随事务回滚，实际 err=%v", err)
	}

	// 正常情况两者应同时写入。
	tenant2 := &domain.Tenant{ID: "t_ok", Name: "正常企业", Code: "OK", Status: domain.TenantActive, CreatedAt: now, UpdatedAt: now}
	owner2 := &domain.User{
		ID: "u3", TenantID: tenant2.ID, Username: "bob", PasswordHash: "z",
		DisplayName: "Bob", Role: domain.RoleOwner, Status: domain.UserActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := tenants.CreateWithOwner(ctx, tenant2, owner2); err != nil {
		t.Fatalf("正常注册失败: %v", err)
	}
	if _, err := tenants.Get(ctx, tenant2.ID); err != nil {
		t.Fatalf("企业未写入: %v", err)
	}
	if got, err := users.GetByUsername(ctx, "bob"); err != nil || got.ID != "u3" {
		t.Fatalf("管理员未写入: got=%v err=%v", got, err)
	}
}
