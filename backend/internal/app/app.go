// Package app 是后端组合根：按依赖顺序打开基础设施、构造各能力模块并暴露 HTTP 入口。
package app

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"

	"github.com/aics/ai-customer-service/internal/ai/agentrt"
	"github.com/aics/ai-customer-service/internal/api"
	"github.com/aics/ai-customer-service/internal/service/auth"
	"github.com/aics/ai-customer-service/internal/bootstrap"
	"github.com/aics/ai-customer-service/internal/service/chat"
	"github.com/aics/ai-customer-service/internal/config"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/service/guard"
	"github.com/aics/ai-customer-service/internal/service/knowledge"
	"github.com/aics/ai-customer-service/internal/ai/llm"
	"github.com/aics/ai-customer-service/internal/service/modelconfig"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/qa"
	"github.com/aics/ai-customer-service/internal/service/report"
	"github.com/aics/ai-customer-service/internal/ai/rag/rerank"
	"github.com/aics/ai-customer-service/internal/ai/rag/rewrite"
	"github.com/aics/ai-customer-service/internal/store/sqlite"
	"github.com/aics/ai-customer-service/internal/service/tenancy"
	"github.com/aics/ai-customer-service/internal/service/workspace"
)

// App 持有进程级资源，关闭时统一释放。
type App struct {
	store   *sqlite.Store
	runtime *agentrt.Runtime
	handler http.Handler
}

// Handler 返回已装配中间件与路由的 HTTP 处理器。
func (a *App) Handler() http.Handler { return a.handler }

// Close 先停止智能体运行时（含 MCP 连接），再关闭存储。
func (a *App) Close() error {
	a.runtime.Close()
	return a.store.Close()
}

// repositories 聚合存储实现，后续替换数据库时只需改这一处。
type repositories struct {
	tenants       *sqlite.TenantRepo
	users         *sqlite.UserRepo
	tokens        *sqlite.AuthTokenRepo
	sessions      *sqlite.SessionRepo
	events        *sqlite.EventRepo
	qa            *sqlite.QARepo
	sensitive     *sqlite.SensitiveRepo
	knowledge     *sqlite.KnowledgeRepo
	models        *sqlite.ModelRepo
	workspaces    *sqlite.WorkspaceRepo
	reports       *sqlite.ReportRepo
	agentSessions *sqlite.AgentSessionService
}

func newRepositories(store *sqlite.Store) repositories {
	return repositories{
		tenants:       sqlite.NewTenantRepo(store),
		users:         sqlite.NewUserRepo(store),
		tokens:        sqlite.NewAuthTokenRepo(store),
		sessions:      sqlite.NewSessionRepo(store),
		events:        sqlite.NewEventRepo(store),
		qa:            sqlite.NewQARepo(store),
		sensitive:     sqlite.NewSensitiveRepo(store),
		knowledge:     sqlite.NewKnowledgeRepo(store),
		models:        sqlite.NewModelRepo(store),
		workspaces:    sqlite.NewWorkspaceRepo(store),
		reports:       sqlite.NewReportRepo(store),
		agentSessions: sqlite.NewAgentSessionService(store),
	}
}

// knowledgeModule 拥有知识库、问答库与敏感词的数据及其检索缓存。
type knowledgeModule struct {
	kb           *knowledge.Service
	guardFilter  *guard.SensitiveGuard
	guardService *guard.Service
	matcher      *qa.Matcher
	qaService    *qa.Service
}

func newKnowledgeModule(ctx context.Context, cfg *config.Config, repos repositories, versions port.DataVersionReader, logger *slog.Logger) (*knowledgeModule, error) {
	kb, err := knowledge.NewService(ctx, repos.knowledge, knowledge.NewHashEmbedder(cfg.EmbeddingDim), versions)
	if err != nil {
		return nil, err
	}
	kb.SetLogger(logger)
	guardFilter, err := guard.New(ctx, repos.sensitive, versions)
	if err != nil {
		return nil, err
	}
	matcher, err := qa.NewMatcher(ctx, repos.qa, versions)
	if err != nil {
		return nil, err
	}
	return &knowledgeModule{
		kb:           kb,
		guardFilter:  guardFilter,
		guardService: guard.NewService(repos.sensitive, guardFilter),
		matcher:      matcher,
		qaService:    qa.NewService(repos.qa, matcher),
	}, nil
}

// New 构造完整应用。任何一步失败都会释放已经打开的资源。
func New(ctx context.Context, cfg *config.Config, logger *slog.Logger) (a *App, err error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	store, err := sqlite.Open(ctx, cfg.DBPath, sqlite.WithEncryptionKey(cfg.EncryptionKey))
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = store.Close()
		}
	}()
	// 存储层日志接入统一日志器，访问日志自动携带 traceId。
	sqlite.SetLogger(logger)
	repos := newRepositories(store)

	knowledgeMod, err := newKnowledgeModule(ctx, cfg, repos, sqlite.NewVersionRepo(store), logger)
	if err != nil {
		return nil, err
	}

	modelService := modelconfig.NewService(repos.models)
	modelService.SetWorkspaces(repos.workspaces)
	modelFactory := llm.NewFactory(cfg)
	toolRegistry := agentrt.NewToolRegistry()
	skillCatalog, err := agentrt.NewSkillCatalog(filepath.Join(cfg.ConfigDir, "skills"))
	if err != nil {
		return nil, err
	}
	mcpManager, err := agentrt.NewMCPManager(filepath.Join(cfg.ConfigDir, "mcp.json"))
	if err != nil {
		return nil, err
	}
	runtime := agentrt.NewRuntime(cfg.AppName, repos.agentSessions, modelFactory, toolRegistry, skillCatalog, mcpManager, logger)
	defer func() {
		if err != nil {
			runtime.Close()
		}
	}()

	reportService := report.New(repos.sessions, repos.events, repos.reports, cfg.ReportsDir)
	workspaceService := workspace.NewService(repos.workspaces)
	workspaceService.SetSessions(repos.sessions)
	knowledgeMod.kb.SetWorkspaces(repos.workspaces)
	workspaceService.SetReferences(repos.models, repos.knowledge, &workspace.CapabilityCatalog{
		Tools:  capabilityNames(toolRegistry.List()),
		Skills: capabilityNames(skillCatalog.List()),
		MCP:    mcpNames(mcpManager.List()),
	})
	sessionService := chat.NewSessionService(repos.sessions, repos.events, repos.workspaces, repos.models)

	provisioningRepo := sqlite.NewProvisioningRepo(store)
	provisioner := bootstrap.NewProvisioner(bootstrap.Deps{
		Config:     cfg,
		Logger:     logger,
		QA:         knowledgeMod.qaService,
		Guard:      knowledgeMod.guardService,
		KB:         knowledgeMod.kb,
		Models:     repos.models,
		Workspaces: repos.workspaces,
		Tools:      toolRegistry,
		Skills:     skillCatalog,
	}, provisioningRepo)

	// 演示数据只在显式开启时创建；生产环境关闭后仅保留已有企业与注册能力。
	if cfg.SeedDemo {
		tenants, err := bootstrap.EnsureTenants(ctx, repos.tenants, logger)
		if err != nil {
			return nil, err
		}
		if err := bootstrap.EnsureUsers(ctx, repos.users, logger); err != nil {
			return nil, err
		}
		for _, tenant := range tenants {
			if err := provisioner.Provision(ctx, tenant.ID); err != nil {
				return nil, err
			}
		}
	}
	// 重试此前注册时初始化失败的企业；单个失败不阻止服务启动。
	provisioner.RetryPending(ctx)

	// 账号服务在构造时就拿到企业初始化器，不依赖创建后补接回调。
	authService := auth.NewService(repos.users, repos.tokens, repos.tenants, logger, provisioner.Provision)
	tenantService := tenancy.NewService(repos.tenants)

	orchestrator := chat.NewOrchestrator(
		cfg, repos.sessions, repos.events, repos.workspaces, repos.models, repos.qa,
		knowledgeMod.matcher, knowledgeMod.guardFilter, knowledgeMod.kb,
		rewrite.New(modelFactory), rerank.NewManager(modelFactory), reportService, runtime, logger,
	)

	server := api.NewServer(cfg, logger, api.Deps{
		Tenants:        repos.tenants,
		TenantService:  tenantService,
		Auth:           authService,
		SessionService: sessionService,
		Events:         repos.events,
		Workspaces:     workspaceService,
		ModelService:   modelService,
		QAService:      knowledgeMod.qaService,
		GuardService:   knowledgeMod.guardService,
		Knowledge:      knowledgeMod.kb,
		Reports:        repos.reports,
		ReportSvc:      reportService,
		Orchestrator:   orchestrator,
		Runtime:        runtime,
		Ready:          store.Ready,
	})
	return &App{store: store, runtime: runtime, handler: server.Handler()}, nil
}

func capabilityNames(items []domain.CapabilityItem) []string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names
}

func mcpNames(items []domain.MCPServer) []string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		names = append(names, item.Name)
	}
	return names
}
