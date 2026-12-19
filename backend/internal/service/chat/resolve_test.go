package chat

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

type stubWorkspaceRepo struct {
	ws  *domain.Workspace
	err error
}

func (r stubWorkspaceRepo) List(context.Context) ([]domain.Workspace, error) { return nil, nil }
func (r stubWorkspaceRepo) Get(context.Context, string) (*domain.Workspace, error) {
	return nil, domain.ErrNotFound
}
func (r stubWorkspaceRepo) GetDefault(context.Context) (*domain.Workspace, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.ws, nil
}
func (r stubWorkspaceRepo) Create(context.Context, *domain.Workspace) error { return nil }
func (r stubWorkspaceRepo) Update(context.Context, *domain.Workspace) error { return nil }
func (r stubWorkspaceRepo) Delete(context.Context, string) error            { return nil }

type stubModelRepo struct {
	model *domain.ModelConfig
	err   error
}

func (r stubModelRepo) ListProviders(context.Context) ([]domain.ModelProvider, error) {
	return nil, nil
}
func (r stubModelRepo) CreateProvider(context.Context, *domain.ModelProvider) error { return nil }
func (r stubModelRepo) DeleteProvider(context.Context, string) error                { return nil }
func (r stubModelRepo) ListModels(context.Context) ([]domain.ModelConfig, error)    { return nil, nil }
func (r stubModelRepo) GetModel(context.Context, string) (*domain.ModelConfig, error) {
	return nil, domain.ErrNotFound
}
func (r stubModelRepo) GetDefaultModel(context.Context) (*domain.ModelConfig, error) {
	if r.err != nil {
		return nil, r.err
	}
	return r.model, nil
}
func (r stubModelRepo) CreateModel(context.Context, *domain.ModelConfig) error { return nil }
func (r stubModelRepo) UpdateModel(context.Context, *domain.ModelConfig) error { return nil }
func (r stubModelRepo) DeleteModel(context.Context, string) error              { return nil }
func (r stubModelRepo) SetDefaultModel(context.Context, string) error          { return nil }

func TestResolveConfigsPropagatesStorageErrors(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	o := &Orchestrator{
		workspaces: stubWorkspaceRepo{err: errors.New("database is locked")},
		models:     stubModelRepo{model: &domain.ModelConfig{ID: "m"}},
	}
	if _, _, err := o.resolveConfigs(ctx, &domain.Session{ID: "s", CreatedAt: time.Now()}); err == nil {
		t.Fatalf("存储错误必须返回，而不是退回到默认工作区")
	}

	o = &Orchestrator{
		workspaces: stubWorkspaceRepo{ws: &domain.Workspace{ID: "ws", ModelConfigID: "m"}},
		models:     stubModelRepo{err: errors.New("database is locked")},
	}
	if _, _, err := o.resolveConfigs(ctx, &domain.Session{ID: "s"}); err == nil {
		t.Fatalf("模型查询失败时必须返回错误，而不是退回到 mock 模型")
	}
}

func TestResolveConfigsFallsBackOnlyWhenMissing(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	o := &Orchestrator{
		workspaces: stubWorkspaceRepo{err: domain.ErrNotFound},
		models:     stubModelRepo{err: domain.ErrNotFound},
	}
	ws, modelCfg, err := o.resolveConfigs(ctx, &domain.Session{ID: "s"})
	if err != nil {
		t.Fatalf("明确不存在时不应报错: %v", err)
	}
	if ws.ID != "default" || modelCfg.Kind != domain.ModelKindMock {
		t.Fatalf("应退回到默认工作区与内置模型: %+v %+v", ws, modelCfg)
	}
}
