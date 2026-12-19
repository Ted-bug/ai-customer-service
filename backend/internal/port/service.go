package port

import (
	"context"

	"github.com/aics/ai-customer-service/internal/domain"
	"trpc.group/trpc-go/trpc-agent-go/model"
)

// ModelFactory 根据模型配置创建 tRPC-Agent-Go 模型实例。
// 后续新增模型供应商时只需实现该接口，无需改动业务代码。
type ModelFactory interface {
	Create(ctx context.Context, cfg domain.ModelConfig) (model.Model, error)
}

// Embedder 文本向量化。默认实现为本地哈希词向量，可替换为远程 embedding 服务。
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float64, error)
	Dimension() int
}

// Guard 分层架构第一层：敏感词拦截。
type Guard interface {
	Inspect(ctx context.Context, text string) (domain.GuardResult, error)
}

// QAMatcher 分层架构第二层：普通 QA 直答。
type QAMatcher interface {
	Match(ctx context.Context, query string) (*domain.QA, float64, error)
}

// Rewriter 多轮 RAG 查询改写，解决指代目标丢失。
type Rewriter interface {
	Rewrite(ctx context.Context, query string, history []domain.HistoryTurn, mode string, cfg domain.ModelConfig) (domain.RewriteResult, error)
}

// Reranker RAG 重排。
type Reranker interface {
	Name() string
	Rerank(ctx context.Context, query string, items []domain.RetrievedChunk, cfg domain.ModelConfig) ([]domain.RetrievedChunk, error)
}

// KnowledgeSource 知识库检索入口，支持本地与第三方知识库。
type KnowledgeSource interface {
	Search(ctx context.Context, kbIDs []string, query string, topK int) ([]domain.RetrievedChunk, error)
}

// KnowledgeManager 知识库文档导入与索引维护。
type KnowledgeManager interface {
	KnowledgeSource
	ImportDocument(ctx context.Context, doc *domain.KnowledgeDocument) (*domain.KnowledgeDocument, error)
	DeleteDocument(ctx context.Context, id string) error
	ListBases(ctx context.Context) ([]domain.KnowledgeBase, error)
	CreateBase(ctx context.Context, kb *domain.KnowledgeBase) error
	DeleteBase(ctx context.Context, id string) error
	ListDocuments(ctx context.Context, kbID string) ([]domain.KnowledgeDocument, error)
}

// ReportBuilder 报告生成。
type ReportBuilder interface {
	Build(ctx context.Context, session *domain.Session) (*domain.ReportContent, error)
}

// ReportService 报告生成与文件读取。报告文件按租户分目录存放。
type ReportService interface {
	Build(ctx context.Context, session *domain.Session) (*domain.ReportContent, error)
	Generate(ctx context.Context, session *domain.Session) (*domain.Report, error)
	FilePath(ctx context.Context, filename string) (string, error)
}

// DataVersionReader 返回指定租户若干数据资源当前的数据版本。
// 资源版本在写入时由数据库自动递增，缓存据此判断是否需要跨实例重建。
type DataVersionReader interface {
	Versions(ctx context.Context, resources ...string) (map[string]int64, error)
}
