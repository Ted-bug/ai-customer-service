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

// TestTenantIsolation 验证核心业务表在多租户下的读写隔离。
func TestTenantIsolation(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "tenant_test.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()

	tenantRepo := NewTenantRepo(store)
	sessionRepo := NewSessionRepo(store)
	qaRepo := NewQARepo(store)
	sensitiveRepo := NewSensitiveRepo(store)
	reportRepo := NewReportRepo(store)

	now := time.Now()
	tenants := []*domain.Tenant{
		{ID: "tenant_a", Name: "企业 A", Code: "A", Status: domain.TenantActive, CreatedAt: now, UpdatedAt: now},
		{ID: "tenant_b", Name: "企业 B", Code: "B", Status: domain.TenantActive, CreatedAt: now, UpdatedAt: now},
	}
	for _, tenant := range tenants {
		if err := tenantRepo.Create(ctx, tenant); err != nil {
			t.Fatalf("创建租户失败: %v", err)
		}
	}
	ctxA := tenantctx.With(ctx, "tenant_a")
	ctxB := tenantctx.With(ctx, "tenant_b")

	// 会话隔离。
	sessionA := &domain.Session{
		ID: "sess_a", UserID: "web-user", Title: "A 会话", Status: domain.SessionActive,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := sessionRepo.Create(ctxA, sessionA); err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}
	if _, err := sessionRepo.Get(ctxB, sessionA.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("租户 B 不应读取到租户 A 的会话，实际 err=%v", err)
	}
	listB, err := sessionRepo.List(ctxB, "web-user")
	if err != nil {
		t.Fatalf("查询会话失败: %v", err)
	}
	if len(listB) != 0 {
		t.Fatalf("租户 B 会话列表应为空，实际 %d", len(listB))
	}

	// QA 隔离。
	if err := qaRepo.Create(ctxA, &domain.QA{
		ID: "qa_a", Question: "如何退款", Answer: "在订单页申请", Enabled: true,
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("创建 QA 失败: %v", err)
	}
	qaB, err := qaRepo.List(ctxB)
	if err != nil {
		t.Fatalf("查询 QA 失败: %v", err)
	}
	if len(qaB) != 0 {
		t.Fatalf("租户 B 不应看到租户 A 的 QA，实际 %d 条", len(qaB))
	}

	// 敏感词：不同租户允许存在相同词。
	for _, tc := range []struct {
		ctx context.Context
		id  string
	}{{ctxA, "sen_a"}, {ctxB, "sen_b"}} {
		if err := sensitiveRepo.Create(tc.ctx, &domain.SensitiveRule{
			ID: tc.id, Word: "违禁词", Category: "测试", Enabled: true, CreatedAt: now,
		}); err != nil {
			t.Fatalf("创建敏感词失败: %v", err)
		}
	}
	rulesA, _ := sensitiveRepo.List(ctxA)
	rulesB, _ := sensitiveRepo.List(ctxB)
	if len(rulesA) != 1 || len(rulesB) != 1 {
		t.Fatalf("敏感词应按租户独立，实际 A=%d B=%d", len(rulesA), len(rulesB))
	}

	// 报告隔离。
	if err := reportRepo.Create(ctxA, &domain.Report{
		ID: "rep_a", SessionID: sessionA.ID, Title: "报告", Filename: "report_sess_a.md", CreatedAt: now,
	}); err != nil {
		t.Fatalf("创建报告失败: %v", err)
	}
	if _, err := reportRepo.Get(ctxB, "rep_a"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("租户 B 不应读取到租户 A 的报告，实际 err=%v", err)
	}

	// 统计与删除。
	stats, err := tenantRepo.Stats(ctx, "tenant_a")
	if err != nil {
		t.Fatalf("统计租户资源失败: %v", err)
	}
	if stats.Sessions != 1 {
		t.Fatalf("租户 A 会话数应为 1，实际 %d", stats.Sessions)
	}
	if err := tenantRepo.Delete(ctx, "tenant_a"); err != nil {
		t.Fatalf("删除租户失败: %v", err)
	}
	if _, err := tenantRepo.Get(ctx, "tenant_a"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("删除后租户应不存在，实际 err=%v", err)
	}
	if _, err := sessionRepo.Get(ctxA, sessionA.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("删除租户后其会话应被清理，实际 err=%v", err)
	}
}
