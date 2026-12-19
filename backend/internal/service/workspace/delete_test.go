package workspace_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/service/workspace"
)

func TestDeleteRejectsWorkspaceUsedBySession(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "ws.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	wsRepo := sqlite.NewWorkspaceRepo(store)
	sessionRepo := sqlite.NewSessionRepo(store)
	svc := workspace.NewService(wsRepo)
	svc.SetSessions(sessionRepo)

	created, err := svc.Create(ctx, domain.WorkspacePatch{Name: strPtr("被引用工作区")})
	if err != nil {
		t.Fatalf("创建工作区失败: %v", err)
	}
	now := time.Now()
	if err := sessionRepo.Create(ctx, &domain.Session{
		ID: "sess_ref", UserID: "u1", Title: "会话", Status: domain.SessionActive,
		WorkspaceID: created.ID, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}
	err = svc.Delete(ctx, created.ID)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindConflict {
		t.Fatalf("被会话引用的工作区应拒绝删除，实际: %v", err)
	}
}

func strPtr(v string) *string { return &v }
