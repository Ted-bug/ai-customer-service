// Package chat 实现分层回复编排：敏感词拦截 -> QA 直答 -> RAG + LLM。
package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/aics/ai-customer-service/internal/ai/agentrt"
	"github.com/aics/ai-customer-service/internal/ai/rag/rerank"
	"github.com/aics/ai-customer-service/internal/config"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/apperr"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/pkg/textutil"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
	"github.com/aics/ai-customer-service/internal/service/guard"
	"trpc.group/trpc-go/trpc-agent-go/model"
	"trpc.group/trpc-go/trpc-agent-go/tool/awaitreply"
)

// Emitter 向前端推送 SSE 事件。
type Emitter func(event string, data any) error

// Request 一轮对话请求。
type Request struct {
	SessionID string
	UserID    string
	Message   string
	RequestID string
	// Reserved 表示调用方已通过 Reserve 占用了该会话，Chat 会接管这次占用。
	Reserved bool
}

// Orchestrator 对话编排器。
type Orchestrator struct {
	cfg        *config.Config
	sessions   port.SessionRepository
	events     port.EventRepository
	workspaces port.WorkspaceRepository
	models     port.ModelRepository
	qaRepo     port.QARepository
	matcher    port.QAMatcher
	guard      port.Guard
	kb         port.KnowledgeManager
	rewriter   port.Rewriter
	rerankers  *rerank.Manager
	reports    port.ReportService
	runtime    *agentrt.Runtime
	logger     *slog.Logger

	mu      sync.Mutex
	running map[string]*runHandle
}

type runHandle struct {
	cancel    context.CancelFunc
	cancelled bool
	reserved  bool
}

// NewOrchestrator 创建编排器。
func NewOrchestrator(
	cfg *config.Config,
	sessions port.SessionRepository,
	events port.EventRepository,
	workspaces port.WorkspaceRepository,
	models port.ModelRepository,
	qaRepo port.QARepository,
	matcher port.QAMatcher,
	guardFilter port.Guard,
	kb port.KnowledgeManager,
	rewriter port.Rewriter,
	rerankManager *rerank.Manager,
	reports port.ReportService,
	runtime *agentrt.Runtime,
	logger *slog.Logger,
) *Orchestrator {
	return &Orchestrator{
		cfg:        cfg,
		sessions:   sessions,
		events:     events,
		workspaces: workspaces,
		models:     models,
		qaRepo:     qaRepo,
		matcher:    matcher,
		guard:      guardFilter,
		kb:         kb,
		rewriter:   rewriter,
		rerankers:  rerankManager,
		reports:    reports,
		runtime:    runtime,
		logger:     logger,
		running:    map[string]*runHandle{},
	}
}

// Reserve 在建立 SSE 连接前原子占用会话，避免同一会话并发生成。
// 返回的 release 必须在 Chat 结束后调用；若 Chat 接管了占用，release 仍是幂等的。
func (o *Orchestrator) Reserve(sessionID string) (func(), bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if _, exists := o.running[sessionID]; exists {
		return nil, false
	}
	handle := &runHandle{}
	o.running[sessionID] = handle
	release := func() {
		o.mu.Lock()
		if o.running[sessionID] == handle {
			delete(o.running, sessionID)
		}
		o.mu.Unlock()
	}
	return release, true
}

// IsRunning 返回指定会话是否正在生成。
func (o *Orchestrator) IsRunning(sessionID string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	_, ok := o.running[sessionID]
	return ok
}

// Cancel 中断指定会话正在进行的生成。
func (o *Orchestrator) Cancel(sessionID string) bool {
	o.mu.Lock()
	handle, ok := o.running[sessionID]
	if ok {
		handle.cancelled = true
	}
	o.mu.Unlock()
	if !ok {
		return false
	}
	if handle.cancel != nil {
		handle.cancel()
	}
	return true
}

// Chat 执行一轮对话，通过 emit 推送流式事件。
func (o *Orchestrator) Chat(ctx context.Context, req Request, emit Emitter) error {
	start := time.Now()
	log := trace.Logger(ctx, o.logger)
	session, err := o.sessions.Get(ctx, req.SessionID)
	if err != nil {
		log.Warn("对话结束：会话不存在", "sessionId", req.SessionID, "error", err)
		return err
	}
	log.Info("对话开始", "sessionId", session.ID, "userId", req.UserID,
		"messageLength", len([]rune(req.Message)))
	ws, modelCfg, err := o.resolveConfigs(ctx, session)
	if err != nil {
		log.Error("对话结束：配置解析失败", "sessionId", session.ID, "error", err)
		return err
	}
	reqID := req.RequestID
	if reqID == "" {
		reqID = idgen.New("req")
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	o.mu.Lock()
	handle, exists := o.running[session.ID]
	if exists && !(req.Reserved && !handle.reserved) {
		o.mu.Unlock()
		log.Warn("对话结束：同一会话正在生成", "sessionId", session.ID)
		return apperr.Conflictf("该会话正在生成回复，请稍后再试")
	}
	if !exists {
		handle = &runHandle{}
		o.running[session.ID] = handle
	}
	handle.cancel = cancel
	handle.reserved = true
	alreadyCancelled := handle.cancelled
	o.mu.Unlock()
	defer func() {
		o.mu.Lock()
		if o.running[session.ID] == handle {
			delete(o.running, session.ID)
		}
		o.mu.Unlock()
	}()
	if alreadyCancelled {
		return context.Canceled
	}

	resumed := session.Status == domain.SessionAwaitingUser || session.Status == domain.SessionInterrupted
	pendingQuestion := session.PendingQuestion
	history := o.loadHistory(ctx, session.ID)

	// 记录 C 端用户消息。
	o.appendClientEvent(ctx, session.ID, domain.EventUserMessage, "user", req.Message, reqID, map[string]any{
		"resumed":   resumed,
		"requestId": reqID,
	})

	session.LastMessage = textutil.Truncate(req.Message, 80)
	if strings.TrimSpace(session.Title) == "" || session.Title == "新会话" {
		session.Title = textutil.Truncate(req.Message, 24)
	}
	session.MessageCount++
	session.Status = domain.SessionActive
	session.PendingQuestion = ""
	session.UpdatedAt = time.Now()
	_ = o.sessions.Update(ctx, session)

	o.appendFrameworkEvent(ctx, session.ID, domain.EventPipelineStart, reqID, map[string]any{
		"workspaceId": ws.ID,
		"model":       modelCfg.Name,
		"modelKind":   modelCfg.Kind,
		"resumed":     resumed,
	})
	if resumed {
		o.appendFrameworkEvent(ctx, session.ID, domain.EventPipelineResume, reqID, map[string]any{
			"pendingQuestion": pendingQuestion,
		})
	}
	_ = emit(domain.SSEEventSession, map[string]any{
		"sessionId":       session.ID,
		"title":           session.Title,
		"status":          session.Status,
		"workspaceId":     ws.ID,
		"model":           modelCfg.Name,
		"resumed":         resumed,
		"pendingQuestion": pendingQuestion,
	})
	_ = emit(domain.SSEEventStage, domain.StageEventPayload{Stage: domain.StageGuard, Status: domain.StageStatusRunning})

	// 第一层：敏感词拦截。词库不可用时失败关闭，不进入后续回复流程。
	result, guardErr := o.guard.Inspect(ctx, req.Message)
	if guardErr != nil {
		log.Error("敏感词检测不可用", "sessionId", session.ID, "error", guardErr)
		o.appendFrameworkEvent(ctx, session.ID, domain.EventRunError, reqID, map[string]any{
			"stage": domain.StageGuard, "error": guardErr.Error(),
		})
		_ = emit(domain.SSEEventStage, domain.StageEventPayload{
			Stage: domain.StageGuard, Status: domain.StageStatusFailed, Detail: "内容安全检测不可用",
		})
		o.failRun(ctx, session, reqID, emit, errors.New("内容安全检测暂不可用，请稍后重试"))
		return nil
	}
	if result.Blocked {
		reply := guard.SafeReply(result)
		log.Warn("敏感词拦截命中", "sessionId", session.ID, "word", result.Word, "category", result.Category)
		o.appendFrameworkEvent(ctx, session.ID, domain.EventGuardBlocked, reqID, map[string]any{
			"word":     result.Word,
			"category": result.Category,
		})
		_ = emit(domain.SSEEventStage, domain.StageEventPayload{
			Stage: domain.StageGuard, Status: domain.StageStatusBlocked, Detail: result.Category,
		})
		o.persistAssistant(ctx, session, reply, reqID, map[string]any{
			"layer":    "sensitive",
			"blocked":  true,
			"rule":     result.Word,
			"category": result.Category,
		}, emit)
		o.finishRun(ctx, session, emit, reqID, "blocked", start)
		return nil
	}
	o.appendFrameworkEvent(ctx, session.ID, domain.EventGuardPassed, reqID, nil)
	_ = emit(domain.SSEEventStage, domain.StageEventPayload{Stage: domain.StageGuard, Status: domain.StageStatusPassed})
	log.Debug("敏感词检测通过", "sessionId", session.ID)

	// 第二层：普通 QA 直答。
	matched, score, err := o.matcher.Match(ctx, req.Message)
	if err != nil {
		log.Warn("QA 匹配失败", "sessionId", session.ID, "error", err)
	}
	if matched != nil {
		log.Info("QA 直答命中", "sessionId", session.ID, "qaId", matched.ID, "score", score, "category", matched.Category)
		o.appendFrameworkEvent(ctx, session.ID, domain.EventQAHit, reqID, map[string]any{
			"qaId":     matched.ID,
			"question": matched.Question,
			"score":    score,
			"category": matched.Category,
		})
		_ = o.qaRepo.IncrementHit(ctx, matched.ID)
		_ = emit(domain.SSEEventStage, domain.StageEventPayload{
			Stage: domain.StageQA, Status: domain.StageStatusHit, Detail: matched.Category,
		})
		o.persistAssistant(ctx, session, matched.Answer, reqID, map[string]any{
			"layer":    "qa",
			"qaId":     matched.ID,
			"score":    score,
			"category": matched.Category,
			"sources":  []domain.Source{},
		}, emit)
		o.finishRun(ctx, session, emit, reqID, "qa", start)
		return nil
	}
	o.appendFrameworkEvent(ctx, session.ID, domain.EventQAMiss, reqID, map[string]any{"score": score})
	_ = emit(domain.SSEEventStage, domain.StageEventPayload{Stage: domain.StageQA, Status: domain.StageStatusMiss})
	log.Debug("QA 未命中，转入 RAG", "sessionId", session.ID, "score", score)

	// 第三层：RAG 检索 + LLM 生成。
	return o.runRAG(ctx, runCtx, session, ws, modelCfg, reqID, req.Message, history, resumed, pendingQuestion, emit, start)
}

func (o *Orchestrator) runRAG(
	ctx context.Context,
	runCtx context.Context,
	session *domain.Session,
	ws *domain.Workspace,
	modelCfg *domain.ModelConfig,
	reqID, message string,
	history []domain.HistoryTurn,
	resumed bool,
	pendingQuestion string,
	emit Emitter,
	start time.Time,
) error {
	query := message
	log := trace.Logger(ctx, o.logger)
	_ = emit(domain.SSEEventStage, domain.StageEventPayload{
		Stage: domain.StageRAG, Status: domain.StageStatusRunning, Detail: "检索知识库",
	})

	// 可选：多轮查询改写。
	if ws.EnableRewrite {
		rewriteResult, err := o.rewriter.Rewrite(ctx, message, history, ws.RewriteMode, *modelCfg)
		if err != nil {
			log.Warn("查询改写失败", "sessionId", session.ID, "mode", ws.RewriteMode, "error", err)
		} else {
			log.Info("查询改写完成", "sessionId", session.ID, "mode", rewriteResult.Mode,
				"applied", rewriteResult.Applied, "query", textutil.Truncate(rewriteResult.Query, 120))
			o.appendFrameworkEvent(ctx, session.ID, domain.EventRAGRewrite, reqID, map[string]any{
				"original":  message,
				"rewritten": rewriteResult.Query,
				"applied":   rewriteResult.Applied,
				"mode":      rewriteResult.Mode,
				"reason":    rewriteResult.Reason,
			})
			if rewriteResult.Applied && strings.TrimSpace(rewriteResult.Query) != "" {
				query = rewriteResult.Query
			}
		}
	}

	topK := ws.TopK
	if topK <= 0 {
		topK = 4
	}
	candidates, err := o.kb.Search(ctx, ws.KnowledgeBaseIDs, query, topK*2)
	if err != nil {
		log.Warn("知识检索失败", "sessionId", session.ID, "error", err)
		o.appendFrameworkEvent(ctx, session.ID, domain.EventRunError, reqID, map[string]any{
			"stage": "retrieve", "error": err.Error(),
		})
	}
	log.Info("知识检索完成", "sessionId", session.ID, "query", textutil.Truncate(query, 120),
		"candidates", len(candidates), "topK", topK)
	o.appendFrameworkEvent(ctx, session.ID, domain.EventRAGRetrieve, reqID, map[string]any{
		"query":      query,
		"candidates": debugChunks(candidates),
		"count":      len(candidates),
	})

	ranked := candidates
	if ws.EnableRerank && len(candidates) > 1 {
		reranker := o.rerankers.Get(ws.RerankMode)
		reranked, err := reranker.Rerank(ctx, query, candidates, *modelCfg)
		if err != nil {
			log.Warn("检索重排失败", "sessionId", session.ID, "mode", reranker.Name(), "error", err)
		} else {
			ranked = reranked
			log.Info("检索重排完成", "sessionId", session.ID, "mode", reranker.Name(), "count", len(ranked))
		}
		o.appendFrameworkEvent(ctx, session.ID, domain.EventRAGRerank, reqID, map[string]any{
			"mode":   reranker.Name(),
			"before": debugChunks(candidates),
			"after":  debugChunks(ranked),
		})
	}

	selected := make([]domain.RetrievedChunk, 0, topK)
	for _, chunk := range ranked {
		if chunk.Score < ws.RAGThreshold {
			continue
		}
		selected = append(selected, chunk)
		if len(selected) >= topK {
			break
		}
	}
	if len(selected) == 0 {
		o.appendFrameworkEvent(ctx, session.ID, domain.EventRAGMiss, reqID, map[string]any{
			"query":     query,
			"threshold": ws.RAGThreshold,
		})
		_ = emit(domain.SSEEventStage, domain.StageEventPayload{
			Stage: domain.StageRAG, Status: domain.StageStatusMiss, Detail: "未命中知识库，转为通用回答",
		})
	} else {
		_ = emit(domain.SSEEventStage, domain.StageEventPayload{
			Stage: domain.StageRAG, Status: domain.StageStatusHit, Detail: fmt.Sprintf("命中 %d 条资料", len(selected)),
		})
	}

	sources := buildSources(selected)
	instruction := buildInstruction(ws, selected, resumed, pendingQuestion)

	toolDeps := agentrt.ToolDeps{
		SessionID:     session.ID,
		UserID:        session.UserID,
		Message:       message,
		Knowledge:     o.kb,
		KnowledgeIDs:  ws.KnowledgeBaseIDs,
		ReportService: o.reports,
		SessionRepo:   o.sessions,
	}
	log.Info("模型调用开始", "sessionId", session.ID, "model", modelCfg.Name,
		"kind", modelCfg.Kind, "tools", len(ws.EnabledTools), "skills", len(ws.EnabledSkills), "mcp", len(ws.EnabledMCP))
	stream, err := o.runtime.Run(runCtx, agentrt.RunRequest{
		UserID:      session.UserID,
		SessionID:   session.ID,
		Message:     message,
		Instruction: instruction,
		RequestID:   reqID,
		ModelConfig: *modelCfg,
		Temperature: ws.Temperature,
		TopP:        ws.TopP,
		MaxTokens:   ws.MaxTokens,
		ToolNames:   ws.EnabledTools,
		ToolDeps:    toolDeps,
		SkillNames:  ws.EnabledSkills,
		MCPNames:    ws.EnabledMCP,
	})
	if err != nil {
		log.Error("模型调用失败", "sessionId", session.ID, "model", modelCfg.Name, "error", err)
		o.failRun(ctx, session, reqID, emit, err)
		return nil
	}
	log.Info("模型调用已启动", "sessionId", session.ID, "model", modelCfg.Name)

	var (
		full      strings.Builder
		streamed  bool
		toolCalls = []domain.ToolCallRecord{}
		awaitUser bool
		usage     map[string]any
		streamErr error
	)
	seenToolCall := map[string]struct{}{}
	for evt := range stream {
		if evt == nil {
			continue
		}
		if evt.Error != nil {
			streamErr = errors.New(evt.Error.Message)
			o.appendFrameworkEvent(ctx, session.ID, domain.EventRunError, reqID, map[string]any{
				"stage": "agent", "error": evt.Error.Message, "type": evt.Error.Type,
			})
			continue
		}
		if len(evt.Choices) == 0 {
			continue
		}
		choice := evt.Choices[0]
		if evt.IsPartial {
			if choice.Delta.Content != "" {
				full.WriteString(choice.Delta.Content)
				streamed = true
				_ = emit(domain.SSEEventDelta, map[string]any{"content": choice.Delta.Content})
			}
			continue
		}
		// 非流式（完整）事件：保留框架原始信息。
		o.appendFrameworkEvent(ctx, session.ID, domain.EventAgentEvent, reqID, summarizeAgentEvent(evt))
		if evt.Usage != nil {
			usage = map[string]any{
				"promptTokens":     evt.Usage.PromptTokens,
				"completionTokens": evt.Usage.CompletionTokens,
				"totalTokens":      evt.Usage.TotalTokens,
			}
		}
		if choice.Message.Role == model.RoleTool {
			record := domain.ToolCallRecord{
				Name:   choice.Message.ToolName,
				Result: choice.Message.Content,
				Status: "ok",
			}
			toolCalls = append(toolCalls, record)
			log.Info("工具调用结果", "sessionId", session.ID, "tool", record.Name,
				"resultLength", len([]rune(record.Result)))
			o.appendFrameworkEvent(ctx, session.ID, domain.EventAgentToolResult, reqID, map[string]any{
				"name": record.Name, "result": record.Result,
			})
			_ = emit(domain.SSEEventTool, map[string]any{"type": "result", "name": record.Name, "result": record.Result})
			continue
		}
		if len(choice.Message.ToolCalls) > 0 {
			for _, tc := range choice.Message.ToolCalls {
				key := tc.ID + tc.Function.Name
				if _, ok := seenToolCall[key]; ok {
					continue
				}
				seenToolCall[key] = struct{}{}
				if tc.Function.Name == awaitreply.ToolName {
					awaitUser = true
					o.appendFrameworkEvent(ctx, session.ID, domain.EventAgentInterrupt, reqID, map[string]any{
						"tool": tc.Function.Name,
					})
					continue
				}
				record := domain.ToolCallRecord{
					Name:      tc.Function.Name,
					Arguments: string(tc.Function.Arguments),
					Status:    "called",
				}
				toolCalls = append(toolCalls, record)
				log.Info("工具调用发起", "sessionId", session.ID, "tool", record.Name)
				o.appendFrameworkEvent(ctx, session.ID, domain.EventAgentToolCall, reqID, map[string]any{
					"name": record.Name, "arguments": record.Arguments,
				})
				_ = emit(domain.SSEEventTool, map[string]any{"type": "call", "name": record.Name, "arguments": record.Arguments})
			}
			continue
		}
		if choice.Message.Content != "" && !streamed {
			full.Reset()
			full.WriteString(choice.Message.Content)
			streamed = true
			_ = emit(domain.SSEEventDelta, map[string]any{"content": choice.Message.Content})
		}
	}

	answer := strings.TrimSpace(full.String())
	cancelled := errors.Is(runCtx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.Canceled)

	if cancelled {
		log.Warn("生成被中断", "sessionId", session.ID, "requestId", reqID,
			"partialLength", len([]rune(answer)))
		if answer == "" {
			answer = "（生成已被中断）"
		}
		o.appendFrameworkEvent(ctx, session.ID, domain.EventRunCancelled, reqID, map[string]any{
			"partial": textutil.Truncate(answer, 200),
		})
		o.persistAssistant(ctx, session, answer, reqID, map[string]any{
			"layer":       "rag",
			"interrupted": true,
			"sources":     sources,
			"toolCalls":   toolCalls,
			"model":       modelCfg.Name,
		}, emit)
		session.Status = domain.SessionInterrupted
		session.PendingQuestion = pendingQuestion
		session.UpdatedAt = time.Now()
		_ = o.sessions.Update(ctx, session)
		_ = emit(domain.SSEEventDone, map[string]any{"status": "interrupted", "requestId": reqID})
		return nil
	}

	if answer == "" {
		if streamErr != nil {
			o.failRun(ctx, session, reqID, emit, streamErr)
			return nil
		}
		o.failRun(ctx, session, reqID, emit, errors.New("模型未返回有效内容"))
		return nil
	}

	payload := map[string]any{
		"layer":          "rag",
		"sources":        sources,
		"toolCalls":      toolCalls,
		"model":          modelCfg.Name,
		"rewrittenQuery": query,
		"usage":          usage,
	}
	o.persistAssistant(ctx, session, answer, reqID, payload, emit)

	if awaitUser {
		session.Status = domain.SessionAwaitingUser
		session.PendingQuestion = answer
		session.UpdatedAt = time.Now()
		_ = o.sessions.Update(ctx, session)
		o.appendClientEvent(ctx, session.ID, domain.EventInterrupt, "assistant", answer, reqID, map[string]any{
			"pendingQuestion": answer,
		})
		_ = emit(domain.SSEEventInterrupt, map[string]any{"question": answer})
	} else {
		session.PendingQuestion = ""
	}
	o.finishRun(ctx, session, emit, reqID, "ok", start)
	return nil
}
