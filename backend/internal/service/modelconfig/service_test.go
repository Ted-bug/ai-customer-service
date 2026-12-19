package modelconfig_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/aics/ai-customer-service/internal/service/modelconfig"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestSetDefaultRejectsMissingModel(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	svc := modelconfig.NewService(sqlite.NewModelRepo(store))
	err = svc.SetDefault(ctx, "missing")
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Kind != apperr.KindNotFound {
		t.Fatalf("应返回未找到的业务错误，实际: %v", err)
	}
	if _, err := svc.Create(ctx, modelconfig.CreateInput{}); !errors.As(err, &appErr) || appErr.Kind != apperr.KindInvalid {
		t.Fatalf("空模型标识应返回参数错误，实际: %v", err)
	}
}
