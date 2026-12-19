package knowledge_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/knowledge"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
)

func TestIndexSeesWriteFromAnotherInstance(t *testing.T) {
	ctx := tenantctx.With(context.Background(), "tenant_test")
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "kb.db"))
	if err != nil {
		t.Fatalf("打开数据库失败: %v", err)
	}
	defer store.Close()

	repo := sqlite.NewKnowledgeRepo(store)
	versions := sqlite.NewVersionRepo(store)
	embedder := knowledge.NewHashEmbedder(128)
	svcA, err := knowledge.NewService(ctx, repo, embedder, versions)
	if err != nil {
		t.Fatalf("创建实例 A 失败: %v", err)
	}
	svcB, err := knowledge.NewService(ctx, repo, embedder, versions)
	if err != nil {
		t.Fatalf("创建实例 B 失败: %v", err)
	}

	// A 先检索一次，缓存空索引。
	if hits, err := svcA.Search(ctx, nil, "退款申请流程", 3); err != nil || len(hits) != 0 {
		t.Fatalf("初始不应命中: hits=%v err=%v", hits, err)
	}

	// B 创建知识库并导入文档。
	base := &domain.KnowledgeBase{ID: "kb_cross", Name: "售后", Kind: domain.KnowledgeLocal}
	if err := svcB.CreateBase(ctx, base); err != nil {
		t.Fatalf("创建知识库失败: %v", err)
	}
	doc := &domain.KnowledgeDocument{
		KBID: base.ID, Title: "退款政策", Content: "# 退款申请流程\n\n用户在订单页提交退款申请，审核通过后原路退回。",
	}
	if _, err := svcB.ImportDocument(ctx, doc); err != nil {
		t.Fatalf("导入文档失败: %v", err)
	}

	// A 的索引版本已过期，应自动重建并检索到新文档。
	hits, err := svcA.Search(ctx, []string{base.ID}, "退款申请流程", 3)
	if err != nil {
		t.Fatalf("实例 A 检索失败: %v", err)
	}
	if len(hits) == 0 {
		t.Fatalf("实例 A 应感知版本变化并检索到新文档")
	}
}
