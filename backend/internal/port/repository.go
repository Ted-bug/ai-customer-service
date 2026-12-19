// Package port 定义业务依赖的接口（依赖倒置）。
// service 层只依赖这些接口，SQLite / 模型 / 检索等实现均可替换。
package port

import (
	"context"
	"time"

	"github.com/aics/ai-customer-service/internal/domain"
)

// UserRepository 账号存储。用户名全局唯一，账号归属决定了其所属租户。
type UserRepository interface {
	Create(ctx context.Context, u *domain.User) error
	Get(ctx context.Context, id string) (*domain.User, error)
	// GetByUsername 按用户名查询（跨租户全局唯一），用于登录与注册查重。
	GetByUsername(ctx context.Context, username string) (*domain.User, error)
	ListByTenant(ctx context.Context, tenantID string) ([]domain.User, error)
	Update(ctx context.Context, u *domain.User) error
}

// AuthTokenRepository 登录令牌存储。仅保存令牌哈希，不保存明文。
type AuthTokenRepository interface {
	Create(ctx context.Context, t *domain.AuthToken) error
	Get(ctx context.Context, tokenHash string) (*domain.AuthToken, error)
	Delete(ctx context.Context, tokenHash string) error
	DeleteByUser(ctx context.Context, userID string) error
	DeleteExpired(ctx context.Context, before time.Time) error
}

// TenantRepository 租户存储。租户是全局资源，读写不按当前租户过滤。
type TenantRepository interface {
	List(ctx context.Context) ([]domain.Tenant, error)
	Get(ctx context.Context, id string) (*domain.Tenant, error)
	GetByCode(ctx context.Context, code string) (*domain.Tenant, error)
	Create(ctx context.Context, t *domain.Tenant) error
	// CreateWithOwner 在同一事务内创建企业与管理员账号。
	CreateWithOwner(ctx context.Context, t *domain.Tenant, owner *domain.User) error
	Update(ctx context.Context, t *domain.Tenant) error
	Delete(ctx context.Context, id string) error
	Stats(ctx context.Context, id string) (domain.TenantStats, error)
}

// TenantProvisioningRepository 记录企业初始化的完成状态，未完成的企业会被重试。
type TenantProvisioningRepository interface {
	IsCompleted(ctx context.Context, tenantID string) (bool, error)
	MarkCompleted(ctx context.Context, tenantID string) error
	ListPending(ctx context.Context) ([]string, error)
}

// SessionRepository 会话存储。
type SessionRepository interface {
	Create(ctx context.Context, s *domain.Session) error
	Get(ctx context.Context, id string) (*domain.Session, error)
	List(ctx context.Context, userID string) ([]domain.Session, error)
	Update(ctx context.Context, s *domain.Session) error
	Delete(ctx context.Context, id string) error
	// DeleteWithEvents 在同一事务内删除会话及其事件。
	DeleteWithEvents(ctx context.Context, id string) error
	// CountByWorkspace 统计引用指定工作区的会话数量，用于删除保护。
	CountByWorkspace(ctx context.Context, workspaceID string) (int, error)
}

// EventRepository 事件存储（C 端消息 + 框架事件）。
type EventRepository interface {
	// Append 追加事件并回填 seq。
	Append(ctx context.Context, e *domain.Event) error
	// List 按会话查询事件，channel 为空表示全部。
	List(ctx context.Context, sessionID, channel string, limit int) ([]domain.Event, error)
	DeleteBySession(ctx context.Context, sessionID string) error
	Count(ctx context.Context, sessionID, channel string) (int, error)
}

// QARepository 普通问答库。
type QARepository interface {
	List(ctx context.Context) ([]domain.QA, error)
	Create(ctx context.Context, qa *domain.QA) error
	Delete(ctx context.Context, id string) error
	IncrementHit(ctx context.Context, id string) error
}

// SensitiveRuleRepository 敏感词规则。
type SensitiveRuleRepository interface {
	List(ctx context.Context) ([]domain.SensitiveRule, error)
	ListEnabled(ctx context.Context) ([]domain.SensitiveRule, error)
	Create(ctx context.Context, rule *domain.SensitiveRule) error
	Delete(ctx context.Context, id string) error
}

// KnowledgeRepository 知识库存储。
type KnowledgeRepository interface {
	ListBases(ctx context.Context) ([]domain.KnowledgeBase, error)
	GetBase(ctx context.Context, id string) (*domain.KnowledgeBase, error)
	CreateBase(ctx context.Context, kb *domain.KnowledgeBase) error
	DeleteBase(ctx context.Context, id string) error

	ListDocuments(ctx context.Context, kbID string) ([]domain.KnowledgeDocument, error)
	CreateDocument(ctx context.Context, doc *domain.KnowledgeDocument, chunks []domain.KnowledgeChunk) error
	DeleteDocument(ctx context.Context, id string) error
	ListChunks(ctx context.Context, kbIDs []string) ([]domain.KnowledgeChunk, error)
}

// ModelRepository 模型平台与模型配置。
type ModelRepository interface {
	ListProviders(ctx context.Context) ([]domain.ModelProvider, error)
	CreateProvider(ctx context.Context, p *domain.ModelProvider) error
	DeleteProvider(ctx context.Context, id string) error
	ListModels(ctx context.Context) ([]domain.ModelConfig, error)
	GetModel(ctx context.Context, id string) (*domain.ModelConfig, error)
	GetDefaultModel(ctx context.Context) (*domain.ModelConfig, error)
	CreateModel(ctx context.Context, m *domain.ModelConfig) error
	UpdateModel(ctx context.Context, m *domain.ModelConfig) error
	DeleteModel(ctx context.Context, id string) error
	SetDefaultModel(ctx context.Context, id string) error
}

// WorkspaceRepository 工作区配置。
type WorkspaceRepository interface {
	List(ctx context.Context) ([]domain.Workspace, error)
	Get(ctx context.Context, id string) (*domain.Workspace, error)
	GetDefault(ctx context.Context) (*domain.Workspace, error)
	Create(ctx context.Context, w *domain.Workspace) error
	Update(ctx context.Context, w *domain.Workspace) error
	Delete(ctx context.Context, id string) error
}

// ReportRepository 报告记录。
type ReportRepository interface {
	Create(ctx context.Context, r *domain.Report) error
	ListBySession(ctx context.Context, sessionID string) ([]domain.Report, error)
	Get(ctx context.Context, id string) (*domain.Report, error)
	// GetByFilename 按文件名查询报告，用于下载前校验归属。
	GetByFilename(ctx context.Context, filename string) (*domain.Report, error)
}
