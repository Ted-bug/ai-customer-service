package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestModelAPIKeyEncryptedAtRest(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	path := filepath.Join(t.TempDir(), "secrets.db")
	store, err := Open(ctx, path, WithEncryptionKey("unit-test-encryption-key"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	repo := NewModelRepo(store)
	now := time.Now()
	if err := repo.CreateProvider(ctx, &domain.ModelProvider{
		ID: "prov_1", Name: "OpenAI", Kind: domain.ModelKindOpenAI, BaseURL: "https://api.example.com",
		APIKey: "sk-plain-secret", CreatedAt: now,
	}); err != nil {
		t.Fatalf("创建平台失败: %v", err)
	}
	if err := repo.CreateModel(ctx, &domain.ModelConfig{
		ID: "model_1", ProviderID: "prov_1", Provider: "OpenAI", Name: "gpt", Model: "gpt-4o",
		Kind: domain.ModelKindOpenAI, BaseURL: "https://api.example.com", APIKey: "sk-model-secret",
		Temperature: 0.3, MaxTokens: 1024, CreatedAt: now,
	}); err != nil {
		t.Fatalf("创建模型失败: %v", err)
	}

	var providerKey, modelKey string
	if err := store.DB().QueryRowContext(ctx, `SELECT api_key FROM model_providers WHERE id = ?`, "prov_1").Scan(&providerKey); err != nil {
		t.Fatalf("查询平台密文失败: %v", err)
	}
	if err := store.DB().QueryRowContext(ctx, `SELECT api_key FROM model_configs WHERE id = ?`, "model_1").Scan(&modelKey); err != nil {
		t.Fatalf("查询模型密文失败: %v", err)
	}
	for name, stored := range map[string]string{"platform": providerKey, "model": modelKey} {
		if strings.Contains(stored, "secret") || !strings.HasPrefix(stored, encryptedPrefix) {
			t.Fatalf("%s API Key 应以密文落库，实际: %q", name, stored)
		}
	}

	provider, err := repo.ListProviders(ctx)
	if err != nil || len(provider) != 1 || provider[0].APIKey != "sk-plain-secret" {
		t.Fatalf("平台 API Key 解密失败: %+v err=%v", provider, err)
	}
	model, err := repo.GetModel(ctx, "model_1")
	if err != nil || model.APIKey != "sk-model-secret" {
		t.Fatalf("模型 API Key 解密失败: %+v err=%v", model, err)
	}
	_ = store.Close()
}

func TestStoreReadyRequiresMigrations(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := Open(ctx, filepath.Join(t.TempDir(), "ready.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()
	if err := store.Ready(ctx); err != nil {
		t.Fatalf("正常数据库应就绪: %v", err)
	}
}
