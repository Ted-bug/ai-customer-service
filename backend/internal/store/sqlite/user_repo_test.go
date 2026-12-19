package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func newTestUser(id, tenantID, username string) *domain.User {
	now := time.Now()
	return &domain.User{
		ID:           id,
		TenantID:     tenantID,
		Username:     username,
		PasswordHash: "pbkdf2_sha256$1$00$00",
		DisplayName:  username,
		Role:         domain.RoleOwner,
		Status:       domain.UserActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func TestUserRepoCRUDAndGlobalUsername(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepo(openTestStore(t))

	alice := newTestUser("usr_alice", "tenant_test", "alice")
	if err := repo.Create(ctx, alice); err != nil {
		t.Fatalf("创建账号失败: %v", err)
	}

	got, err := repo.Get(ctx, alice.ID)
	if err != nil {
		t.Fatalf("查询账号失败: %v", err)
	}
	if got.Username != "alice" || got.TenantID != "tenant_test" {
		t.Fatalf("账号内容不符合预期: %+v", got)
	}

	if _, err := repo.GetByUsername(ctx, "alice"); err != nil {
		t.Fatalf("按用户名查询失败: %v", err)
	}

	// 用户名全局唯一：其他租户也不能重复注册。
	dup := newTestUser("usr_dup", "tenant_other", "alice")
	if err := repo.Create(ctx, dup); err == nil {
		t.Fatal("重复用户名应创建失败")
	}

	list, err := repo.ListByTenant(ctx, "tenant_test")
	if err != nil || len(list) != 1 {
		t.Fatalf("按租户查询账号失败: %v, len=%d", err, len(list))
	}
	other, err := repo.ListByTenant(ctx, "tenant_other")
	if err != nil || len(other) != 0 {
		t.Fatalf("其他租户不应看到账号: %v, len=%d", err, len(other))
	}

	alice.DisplayName = "Alice"
	alice.Role = domain.RoleMember
	alice.UpdatedAt = time.Now()
	if err := repo.Update(ctx, alice); err != nil {
		t.Fatalf("更新账号失败: %v", err)
	}
	got, err = repo.Get(ctx, alice.ID)
	if err != nil || got.DisplayName != "Alice" || got.Role != domain.RoleMember {
		t.Fatalf("更新未生效: %v, %+v", err, got)
	}

	if _, err := repo.Get(ctx, "usr_missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("不存在的账号应返回 ErrNotFound，实际: %v", err)
	}
}

func TestAuthTokenRepoLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := NewAuthTokenRepo(openTestStore(t))
	now := time.Now()

	token := &domain.AuthToken{TokenHash: "hash1", UserID: "usr_alice", ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	expired := &domain.AuthToken{TokenHash: "hash2", UserID: "usr_alice", ExpiresAt: now.Add(-time.Hour), CreatedAt: now.Add(-2 * time.Hour)}
	if err := repo.Create(ctx, token); err != nil {
		t.Fatalf("写入令牌失败: %v", err)
	}
	if err := repo.Create(ctx, expired); err != nil {
		t.Fatalf("写入过期令牌失败: %v", err)
	}

	got, err := repo.Get(ctx, "hash1")
	if err != nil || got.UserID != "usr_alice" {
		t.Fatalf("查询令牌失败: %v, %+v", err, got)
	}

	if err := repo.DeleteExpired(ctx, now); err != nil {
		t.Fatalf("清理过期令牌失败: %v", err)
	}
	if _, err := repo.Get(ctx, "hash2"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("过期令牌应被清理，实际: %v", err)
	}

	if err := repo.DeleteByUser(ctx, "usr_alice"); err != nil {
		t.Fatalf("按用户撤销令牌失败: %v", err)
	}
	if _, err := repo.Get(ctx, "hash1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("令牌应被撤销，实际: %v", err)
	}
}
