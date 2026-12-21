package workspace_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/service/workspace"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
)

func newWorkspaceService(t *testing.T) *workspace.Service {
	t.Helper()
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "ws.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	svc := workspace.NewService(sqlite.NewWorkspaceRepo(store))
	svc.SetReferences(sqlite.NewModelRepo(store), sqlite.NewKnowledgeRepo(store), &workspace.CapabilityCatalog{
		Tools: []string{"query_order"},
	})
	return svc
}

func TestCreateRejectsMissingReferences(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	svc := newWorkspaceService(t)
	modelID, kbID, tool := "model_missing", "kb_missing", "unknown_tool"
	cases := []struct {
		name  string
		patch domain.WorkspacePatch
	}{
		{"模型不存在", domain.WorkspacePatch{ModelConfigID: &modelID}},
		{"知识库不存在", domain.WorkspacePatch{KnowledgeBaseIDs: &[]string{kbID}}},
		{"工具不存在", domain.WorkspacePatch{EnabledTools: &[]string{tool}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(ctx, tc.patch)
			var appErr *apperr.Error
			if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid {
				t.Fatalf("应返回引用无效错误，实际: %v", err)
			}
		})
	}
}
