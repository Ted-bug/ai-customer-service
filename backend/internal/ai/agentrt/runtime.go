package agentrt

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/ctxutil/tenantctx"
	"trpc.group/trpc-go/trpc-agent-go/agent"
	"trpc.group/trpc-go/trpc-agent-go/agent/llmagent"
	"trpc.group/trpc-go/trpc-agent-go/event"
	"trpc.group/trpc-go/trpc-agent-go/model"
	"trpc.group/trpc-go/trpc-agent-go/runner"
	"trpc.group/trpc-go/trpc-agent-go/session"
	"trpc.group/trpc-go/trpc-agent-go/tool"
	"trpc.group/trpc-go/trpc-agent-go/tool/awaitreply"
)

// RunRequest 一次智能体运行所需的全部参数。
type RunRequest struct {
	UserID      string
	SessionID   string
	Message     string
	Instruction string
	RequestID   string

	ModelConfig domain.ModelConfig
	Temperature float64
	TopP        float64
	MaxTokens   int

	ToolNames  []string
	ToolDeps   ToolDeps
	SkillNames []string
	MCPNames   []string
}

// Runtime tRPC-Agent-Go 运行时封装。
type Runtime struct {
	appName  string
	sessions session.Service
	factory  port.ModelFactory
	tools    *ToolRegistry
	skills   *SkillCatalog
	mcp      *MCPManager
	logger   *slog.Logger
}

// NewRuntime 创建运行时。
func NewRuntime(
	appName string,
	sessions session.Service,
	factory port.ModelFactory,
	tools *ToolRegistry,
	skills *SkillCatalog,
	mcp *MCPManager,
	logger *slog.Logger,
) *Runtime {
	return &Runtime{
		appName:  appName,
		sessions: sessions,
		factory:  factory,
		tools:    tools,
		skills:   skills,
		mcp:      mcp,
		logger:   logger,
	}
}

// Tools 返回工具注册表。
func (r *Runtime) Tools() *ToolRegistry { return r.tools }

// Skills 返回技能目录。
func (r *Runtime) Skills() *SkillCatalog { return r.skills }

// MCP 返回 MCP 管理器。
func (r *Runtime) MCP() *MCPManager { return r.mcp }

// Run 启动一次流式智能体运行，返回事件通道。
func (r *Runtime) Run(ctx context.Context, req RunRequest) (<-chan *event.Event, error) {
	tenantID := tenantctx.ID(ctx)
	if tenantID == "" {
		return nil, fmt.Errorf("缺少租户上下文，拒绝启动智能体")
	}
	log := trace.Logger(ctx, r.logger)
	modelInstance, err := r.factory.Create(ctx, req.ModelConfig)
	if err != nil {
		log.Error("创建模型实例失败", "model", req.ModelConfig.Name, "kind", req.ModelConfig.Kind, "error", err)
		return nil, err
	}
	log.Info("模型实例已创建", "model", req.ModelConfig.Name, "kind", req.ModelConfig.Kind,
		"sessionId", req.SessionID, "userId", req.UserID)

	temperature := req.Temperature
	topP := req.TopP
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}
	genCfg := model.GenerationConfig{
		Stream:      true,
		Temperature: &temperature,
		TopP:        &topP,
		MaxTokens:   &maxTokens,
	}

	tools := r.tools.Build(req.ToolNames, req.ToolDeps)
	tools = append(tools, awaitreply.New())

	opts := []llmagent.Option{
		llmagent.WithModel(modelInstance),
		llmagent.WithInstruction(req.Instruction),
		llmagent.WithGenerationConfig(genCfg),
		llmagent.WithTools(tools),
		llmagent.WithMaxLLMCalls(6),
		llmagent.WithEnableParallelTools(true),
	}
	if req.SkillNames != nil && r.skills != nil {
		if repo := r.skills.Repository(req.SkillNames); repo != nil {
			opts = append(opts, llmagent.WithSkills(repo))
			log.Info("装载 Skill", "sessionId", req.SessionID, "skills", req.SkillNames)
		}
	}
	if r.mcp != nil {
		if sets := r.mcp.ToolSets(ctx, req.MCPNames); len(sets) > 0 {
			opts = append(opts, llmagent.WithToolSets([]tool.ToolSet(sets)))
			log.Info("装载 MCP 工具集", "sessionId", req.SessionID, "mcp", req.MCPNames, "count", len(sets))
		}
	}

	ag := llmagent.New("customer-service-agent", opts...)
	// 应用名带上租户 ID，tRPC-Agent-Go 的 app/user/session 状态随之天然隔离。
	appName := tenantctx.AgentAppName(r.appName, tenantID)
	// 持久化被取消时的部分 assistant 输出，并启用 await_user_reply 的下一轮路由消费。
	rn := runner.NewRunner(appName, ag,
		runner.WithSessionService(r.sessions),
		runner.WithPersistInterruptedAssistant(true),
		runner.WithAwaitUserReplyRouting(true),
	)
	events, err := rn.Run(ctx, req.UserID, req.SessionID, model.NewUserMessage(req.Message),
		agent.WithRequestID(req.RequestID),
		agent.WithStream(true),
	)
	if err != nil {
		log.Error("启动智能体失败", "sessionId", req.SessionID, "error", err)
		_ = rn.Close()
		return nil, fmt.Errorf("启动智能体失败: %w", err)
	}
	log.Info("智能体运行中", "sessionId", req.SessionID, "appName", appName)

	out := make(chan *event.Event)
	go func() {
		defer close(out)
		defer rn.Close()
		for evt := range events {
			select {
			case <-ctx.Done():
				return
			case out <- evt:
			}
		}
	}()
	return out, nil
}

// Close 释放 MCP 连接。
func (r *Runtime) Close() {
	if r.mcp != nil {
		r.mcp.Close()
	}
}
