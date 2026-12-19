# 后端核心流程说明

本文记录两条核心链路：

1. 后端服务启动路径
2. 一次 Chat 请求的执行路径

---

## 一、后端启动路径

入口文件：`cmd/server/main.go`

```text
main()
 ├─ config.Load()                      // internal/config/config.go，严格读取环境变量并校验
 ├─ logx.New(cfg.AppName)              // 初始化日志器
 └─ run(cfg, logger)
     ├─ signal.NotifyContext(SIGINT / SIGTERM)
     ├─ app.New(ctx, cfg, logger)      // internal/app/app.go，组合根
     │   ├─ cfg.Validate()
     │   ├─ sqlite.Open(DBPath, WithEncryptionKey)
     │   │   ├─ 打开 SQLite（WAL）
     │   │   ├─ 执行基线迁移
     │   │   ├─ 创建租户数据版本触发器
     │   │   └─ 创建空租户写入拦截触发器
     │   ├─ newRepositories(store)     // 构造各 SQLite 仓储
     │   ├─ newKnowledgeModule(...)
     │   │   ├─ knowledge.Service（HashEmbedder + 租户索引缓存）
     │   │   ├─ guard.SensitiveGuard / guard.Service
     │   │   └─ qa.Matcher / qa.Service
     │   ├─ modelconfig.Service + llm.NewFactory
     │   ├─ ToolRegistry / SkillCatalog / MCPManager
     │   ├─ agentrt.NewRuntime(...)    // 对话智能体运行时
     │   ├─ report.New(...)
     │   ├─ workspace.NewService(...) + 引用校验注入
     │   ├─ chat.NewSessionService(...)
     │   ├─ bootstrap.NewProvisioner(...)
     │   ├─ cfg.SeedDemo == true 时：
     │   │   ├─ bootstrap.EnsureTenants()  // 创建演示企业
     │   │   ├─ bootstrap.EnsureUsers()    // 创建演示账号
     │   │   └─ provisioner.Provision()    // 初始化各演示企业数据
     │   ├─ provisioner.RetryPending()     // 重试未完成初始化的企业
     │   ├─ auth.NewService(..., provisioner.Provision)
     │   ├─ tenancy.NewService(...)
     │   ├─ chat.NewOrchestrator(...)
     │   ├─ api.NewServer(cfg, logger, Deps)
     │   └─ server.Handler()               // 组装中间件与路由
     ├─ 启动 goroutine 执行 httpServer.ListenAndServe()
     └─ 等待退出信号或监听错误
         ├─ 收到 SIGINT / SIGTERM → 优雅关闭
         ├─ httpServer.Shutdown(10s)
         └─ defer application.Close()     // 关闭 SQLite 与 runtime
```

### 1.1 配置加载与校验

`config.Load()` 从环境变量读取配置并校验，关键配置包括：

- `SERVER_ADDR`、`APP_NAME`
- `DATA_DIR`、`DB_PATH`、`REPORTS_DIR`、`STATIC_DIR`、`CONFIG_DIR`
- `MODEL_KIND`、`MODEL_NAME`、`MODEL_BASE_URL`、`MODEL_API_KEY`
- `EMBEDDING_DIM`、`STREAM_CHUNK_DELAY_MS`、`MAX_HISTORY_TURNS`
- `DATA_ENCRYPTION_KEY`（模型 API Key 加密密钥）
- `CORS_ALLOW_ORIGINS`
- `SEED_DEMO`

### 1.2 数据库初始化

`sqlite.Open()` 执行：

1. 创建数据目录并打开 SQLite（WAL 模式、开启外键）。
2. 通过 `schema_migrations` 记录并执行基线迁移。
3. 为业务表创建租户维度索引。
4. 创建 `tenant_data_versions` 触发器：业务表写入时递增租户数据版本，供 QA、敏感词、知识库缓存跨实例感知变化。
5. 创建租户守卫触发器：`tenant_id` 为空时拒绝写入。
6. 若配置了 `DATA_ENCRYPTION_KEY`，初始化 AES-256-GCM 加密器，模型 API Key 读写时自动加解密。

### 1.3 企业初始化

企业初始化由 `bootstrap.Provisioner` 负责：

```text
Provision(tenantID)
 ├─ 查询 tenant_provisioning 是否已完成
 ├─ 未完成则执行 bootstrap.Seed(ctx)
 │   ├─ seedSensitive()   // 敏感词
 │   ├─ seedQA()          // QA 对
 │   ├─ seedModels()      // 默认模型
 │   ├─ seedKnowledge()   // 知识库 + 文档切片/向量化
 │   └─ seedWorkspace()   // 默认工作区
 └─ 成功后写入租户初始化完成标记
```

演示企业和账号的定义集中维护在 `internal/bootstrap/demo.go`。

### 1.4 HTTP 中间件与路由

`Server.Handler()` 从外到内的中间件顺序：

```text
httpx.CORS
 → httpx.Trace          // 读取或生成 traceId，写入响应头与上下文
 → httpx.Recover        // 捕获 panic
 → httpx.Logging
 → Server.authResolver  // 校验 Bearer Token，写入 tenantctx + authctx
 → http.ServeMux
    ├─ GET /api/health
    ├─ GET /api/ready
    ├─ 认证路由（注册、登录、登出、当前用户）
    ├─ 企业路由
    ├─ 会话与聊天路由（含 SSE）
    ├─ 模型路由
    ├─ 工作区路由
    ├─ 知识库 / QA / 敏感词路由
    └─ 静态前端资源与 SPA 回退
```

`authResolver` 校验令牌后：

```go
ctx := tenantctx.With(r.Context(), tenant.ID)
ctx = authctx.With(ctx, user, token.TokenHash)
```

后续仓储层统一从 `tenantctx` 读取租户 ID，并强制按租户过滤 SQL。空租户上下文会失败关闭，写入会被数据库触发器拒绝。

---

## 二、一次 Chat 请求的执行路径

接口：`POST /api/sessions/{id}/chat`

请求头：`Authorization: Bearer <token>`

请求体：

```json
{
  "message": "退款怎么申请？",
  "requestId": "可选"
}
```

响应格式：SSE 流。

### 2.1 HTTP 进入与参数校验

```text
Server.Handler()
 → CORS / Trace / Recover / Logging
 → authResolver（校验令牌，写入 tenantctx + authctx）
 → dialogueHandlers.handleChat()          // internal/api/chat.go
```

`handleChat` 执行：

1. `requireSession`：校验会话存在且属于当前登录用户；不存在或越权返回 404。
2. `httpx.DecodeJSON` 解析请求体。
3. 校验 `message` 非空。
4. 读取入口 `traceId`，若未传 `requestId` 则使用 `traceId`。
5. `orchestrator.Reserve(session.ID)` 原子占用会话；同一会话正在生成时直接返回 409。
6. `httpx.NewSSEWriter(w)` 建立 SSE 连接。
7. 调用 `orchestrator.Chat()`：

```go
err = s.orchestrator.Chat(r.Context(), chat.Request{
    SessionID: session.ID,
    UserID:    session.UserID,
    Message:   req.Message,
    RequestID: reqID,
    Reserved:  true,
}, emitter)
```

`emitter` 会在 `session` 和 `done` 事件中补充 `traceId`，其余事件原样写入 SSE。若 `Chat` 返回错误，会继续发送 `error` 与 `done(status=error)` 事件。

### 2.2 Orchestrator 准备阶段

入口：`internal/service/chat/orchestrator.go` 的 `Chat`

```text
Chat(ctx, req, emit)
 ├─ sessions.Get(req.SessionID)            // 读取会话
 ├─ resolveConfigs(ctx, session)           // 解析工作区与模型配置
 ├─ 创建可取消的 runCtx
 ├─ 绑定 running handle
 │   ├─ 已通过 Reserve 占用则接管该占用
 │   ├─ 未占用且不存在则现场登记
 │   └─ 已被其他请求占用则返回 ErrSessionBusy
 ├─ loadHistory(ctx, session.ID)           // 读取历史事件供查询改写使用
 ├─ 写入用户消息事件 user_message
 ├─ 更新会话标题、消息数、状态、更新时间
 ├─ emit("session", ...)
 ├─ appendFrameworkEvent(pipeline.start)
 ├─ 若会话处于中断状态则写入 pipeline.resume
 └─ emit("stage", { stage: "guard", status: "running" })
```

### 2.3 第一层：敏感词拦截

```text
guard.Inspect(ctx, message)
 ├─ 词库不可用
 │   ├─ 失败关闭，不进入后续生成
 │   ├─ emit stage guard failed
 │   ├─ 写入 run.error 事件
 │   └─ failRun() 返回错误提示
 ├─ 命中敏感词
 │   ├─ 生成安全回复
 │   ├─ 写入 guard.blocked 事件
 │   ├─ persistAssistant() 持久化 assistant 消息
 │   └─ finishRun(status=blocked)
 └─ 通过
     ├─ 写入 guard.passed 事件
     ├─ emit stage guard passed
     └─ 进入 QA 层
```

### 2.4 第二层：QA 直答

```text
matcher.Match(ctx, message)
 ├─ 命中
 │   ├─ 写入 qa.hit 事件
 │   ├─ qaRepo.IncrementHit(qaID)
 │   ├─ emit stage qa hit
 │   ├─ persistAssistant() 写入 QA 回答
 │   └─ finishRun(status=qa)
 └─ 未命中
     ├─ 写入 qa.miss 事件
     ├─ emit stage qa miss
     └─ 进入 RAG + LLM 层
```

### 2.5 第三层：RAG + LLM

入口：`Orchestrator.runRAG`

```text
runRAG(ctx, runCtx, session, ws, modelCfg, ...)
 ├─ emit stage rag running
 ├─ 若 ws.EnableRewrite：
 │   └─ rewriter.Rewrite(ctx, message, history, ws.RewriteMode, *modelCfg)
 │       ├─ 写入 rag.rewrite 事件
 │       └─ 改写成功且启用时使用改写后的 query
 ├─ kb.Search(ctx, ws.KnowledgeBaseIDs, query, topK*2)
 │   ├─ HashEmbedder.Embed(query)            // 查询向量化
 │   ├─ scopeFor(ctx)                        // 获取租户索引，版本变化时重建
 │   ├─ localIndex.search()
 │   │   ├─ 余弦相似度
 │   │   ├─ 关键词覆盖率
 │   │   └─ 标题覆盖率，加权融合
 │   ├─ 第三方知识库（external）HTTP 检索
 │   ├─ 写入 rag.retrieve 事件
 │   └─ 返回候选切片
 ├─ 若 ws.EnableRerank 且候选数 > 1：
 │   └─ reranker.Rerank(...)
 │       └─ 写入 rag.rerank 事件
 ├─ 按 ws.RAGThreshold 过滤并截取 topK
 ├─ 命中为空 → 写入 rag.miss 事件，emit stage rag miss
 │  命中 → emit stage rag hit
 ├─ buildSources(selected)
 ├─ buildInstruction(ws, selected, resumed, pendingQuestion)
 ├─ runtime.Run(runCtx, agentrt.RunRequest{...})
 └─ 消费 runtime 返回的事件通道
```

### 2.6 智能体运行时启动

入口：`internal/ai/agentrt/runtime.go` 的 `Runtime.Run`

```text
Runtime.Run(runCtx, RunRequest)
 ├─ 检查 tenantctx.ID(ctx) 非空，否则拒绝启动
 ├─ llm.Factory.Create(modelCfg)
 │   ├─ kind=mock   → MockModel
 │   └─ kind=openai → trpc-agent-go OpenAI 兼容模型
 ├─ tools.Build(req.ToolNames, req.ToolDeps)
 ├─ 追加 awaitreply 工具（用于中断追问）
 ├─ llmagent.New(...)
 │   ├─ WithModel(modelInstance)
 │   ├─ WithInstruction(req.Instruction)
 │   ├─ WithGenerationConfig(温度 / TopP / MaxTokens / Stream)
 │   ├─ WithTools(tools)
 │   ├─ WithMaxLLMCalls(6)
 │   ├─ WithEnableParallelTools(true)
 │   ├─ 可选 WithSkills(...)
 │   └─ 可选 WithToolSets(MCP)
 ├─ appName = tenantctx.AgentAppName(appName, tenantID)
 ├─ runner.NewRunner(appName, agent, runner.WithSessionService(sessions))
 └─ runner.Run(ctx, userID, sessionID, newUserMessage, WithStream(true))
     → 返回 *event.Event 通道
```

### 2.7 流式事件处理与落库

`Orchestrator` 读取 runtime 事件通道：

```text
for evt := range stream
 ├─ evt.Error != nil
 │   ├─ 记录 run.error 框架事件
 │   └─ 保存 streamErr
 ├─ evt.IsPartial
 │   └─ 追加增量内容 → emit("delta", ...) 通过 SSE 推出
 └─ 完整事件
     ├─ 写入 agent.event 框架事件
     ├─ 识别工具调用 / 工具结果
     │   └─ emit("tool", ...)
     ├─ 识别中断追问
     │   └─ emit("interrupt", ...) 更新 pendingQuestion
     └─ 记录 usage 等元信息
```

流结束后：

1. 若发生中断或等待用户输入，更新会话状态与 `pending_question`。
2. 持久化最终 assistant 消息及其 `payload`（层、来源、工具调用、模型、中断标记等）。
3. 写入完成框架事件。
4. 清理 `running` 中的会话占用。
5. SSE 发送 `done` 事件；期间若出错则发送 `error` 与 `done(status=error)`。

### 2.8 取消生成

```text
POST /api/sessions/{id}/cancel
 → dialogueHandlers.handleCancel
 → orchestrator.Cancel(sessionID)
     ├─ 标记 handle.cancelled
     └─ 调用 run handle 绑定的 cancel()
         → runCtx 被取消
         → runtime 事件流停止
         → Orchestrator 结束流消费并释放占用
```

### 2.9 总体时序简图

```text
前端
 │  POST /api/sessions/{id}/chat (Bearer Token)
 ▼
中间件链：CORS → Trace → Recover → Logging → authResolver
 │  写入 tenantctx + authctx
 ▼
handleChat
 │  会话归属校验、消息校验
 │  orchestrator.Reserve(sessionID)  // 并发保护，失败 409
 │  建立 SSE 连接
 ▼
Orchestrator.Chat
 ├─ 读取会话、解析工作区与模型配置
 ├─ 记录用户消息与 pipeline.start
 ├─ 敏感词拦截 ──命中/不可用──→ 持久化回复 → SSE done → 释放占用
 ├─ QA 直答   ──命中───────→ 持久化回复 → SSE done → 释放占用
 └─ RAG + LLM
     ├─ 查询改写（可选）
     ├─ 知识库检索（HashEmbedder + 本地索引 + 可选外部知识库）
     ├─ 重排（可选）→ 阈值过滤 → 构造来源与指令
     ├─ Runtime.Run
     │   ├─ 检查租户上下文
     │   ├─ 创建模型实例、工具、Skill、MCP
     │   ├─ 以 appName@tenantID 隔离 runner 会话
     │   └─ 启动流式智能体
     ├─ SSE：session / stage / delta / tool / interrupt / done
     └─ 持久化消息、事件 → 释放占用
```

---

## 三、关键文件索引

| 流程 | 文件 |
| --- | --- |
| 进程入口与优雅关闭 | `cmd/server/main.go` |
| 配置加载与校验 | `internal/config/config.go` |
| 组合根与依赖装配 | `internal/app/app.go` |
| 数据库初始化与迁移 | `internal/store/sqlite/db.go` |
| 演示企业与账号 | `internal/bootstrap/demo.go` |
| 企业初始化与重试 | `internal/bootstrap/provisioner.go`、`internal/bootstrap/seed.go` |
| HTTP 服务与中间件 | `internal/api/server.go` |
| 聊天接口 | `internal/api/chat.go`、`internal/api/sessions.go` |
| 对话编排 | `internal/service/chat/orchestrator.go` |
| 知识库检索 | `internal/service/knowledge/service.go`、`internal/service/knowledge/embedder.go`、`internal/service/knowledge/chunker.go` |
| 敏感词拦截 | `internal/service/guard/sensitive.go`、`internal/service/guard/service.go` |
| QA 匹配 | `internal/service/qa/matcher.go`、`internal/service/qa/service.go` |
| 查询改写 | `internal/ai/rag/rewrite/rewriter.go` |
| 重排 | `internal/ai/rag/rerank/reranker.go` |
| 智能体运行时 | `internal/ai/agentrt/runtime.go` |
| 模型工厂 | `internal/ai/llm/factory.go` |
| 会话上下文 | `internal/ctxutil/tenantctx/tenantctx.go`、`internal/ctxutil/authctx/authctx.go` |
