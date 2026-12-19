package knowledge_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/knowledge"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestDeleteBaseRejectsKnowledgeBaseUsedByWorkspace(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "kb.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	kbRepo := sqlite.NewKnowledgeRepo(store)
	wsRepo := sqlite.NewWorkspaceRepo(store)
	svc, err := knowledge.NewService(ctx, kbRepo, knowledge.NewHashEmbedder(64))
	if err != nil {
		t.Fatalf("创建知识库服务失败: %v", err)
	}
	svc.SetWorkspaces(wsRepo)

	base := &domain.KnowledgeBase{ID: "kb_ref", Name: "售后", Kind: domain.KnowledgeLocal}
	if err := svc.CreateBase(ctx, base); err != nil {
		t.Fatalf("创建知识库失败: %v", err)
	}
	ws := &domain.Workspace{ID: "ws_ref", Name: "引用工作区", KnowledgeBaseIDs: []string{base.ID}, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := wsRepo.Create(ctx, ws); err != nil {
		t.Fatalf("创建工作区失败: %v", err)
	}
	err = svc.DeleteBase(ctx, base.ID)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindConflict {
		t.Fatalf("被工作区引用的知识库应拒绝删除，实际: %v", err)
	}
}
