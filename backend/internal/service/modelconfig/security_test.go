package modelconfig_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/modelconfig"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestCreateSupportsZeroTemperatureAndMasksKey(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "models.db"), sqlite.WithEncryptionKey("unit-test-encryption-key"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	svc := modelconfig.NewService(sqlite.NewModelRepo(store))

	zero := 0.0
	maxTokens := 512
	created, err := svc.Create(ctx, modelconfig.CreateInput{
		Model: "gpt-zero", APIKey: "{{SECRET_tvy8obmi}}", Temperature: &zero, MaxTokens: &maxTokens,
	})
	if err != nil {
		t.Fatalf("创建模型失败: %v", err)
	}
	if created.Temperature != 0 {
		t.Fatalf("显式传入 0 温度应被保留，实际 %v", created.Temperature)
	}
	if created.APIKey != "" || !created.HasAPIKey {
		t.Fatalf("创建响应应脱敏并标记 hasApiKey: %+v", created)
	}

	providers, stored, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("查询模型失败: %v", err)
	}
	if len(providers) != 1 || providers[0].APIKey != "" || !providers[0].HasAPIKey {
		t.Fatalf("列表应脱敏平台 API Key: %+v", providers)
	}
	if len(stored) != 1 || stored[0].Temperature != 0 || stored[0].APIKey != "" || !stored[0].HasAPIKey {
		t.Fatalf("列表应返回零温度且不泄露 API Key: %+v", stored)
	}

	badTemp := 2.5
	if _, err := svc.Create(ctx, modelconfig.CreateInput{Model: "bad", Temperature: &badTemp}); err == nil {
		t.Fatal("温度超出范围应校验失败")
	} else {
		var appErr *apperr.Error
		if !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid {
			t.Fatalf("应返回参数错误，实际: %v", err)
		}
	}
	badMax := 0
	if _, err := svc.Create(ctx, modelconfig.CreateInput{Model: "bad", MaxTokens: &badMax}); err == nil {
		t.Fatal("显式传入 0 最大 Token 应校验失败")
	}
}

func TestDeleteRejectsModelUsedByWorkspace(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	modelRepo := sqlite.NewModelRepo(store)
	wsRepo := sqlite.NewWorkspaceRepo(store)
	svc := modelconfig.NewService(modelRepo)
	svc.SetWorkspaces(wsRepo)

	created, err := svc.Create(ctx, modelconfig.CreateInput{Model: "gpt-4o"})
	if err != nil {
		t.Fatalf("创建模型失败: %v", err)
	}
	ws := &domain.Workspace{ID: "ws_ref", Name: "引用工作区", ModelConfigID: created.ID, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	if err := wsRepo.Create(ctx, ws); err != nil {
		t.Fatalf("创建工作区失败: %v", err)
	}
	err = svc.Delete(ctx, created.ID)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindConflict {
		t.Fatalf("被工作区引用的模型应拒绝删除并返回冲突错误，实际: %v", err)
	}
}
