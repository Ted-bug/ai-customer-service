# Agent 运行链路与 tRPC-Agent-Go 组件清单

本文沉淀两部分内容：

1. 一次对话中 Agent 运行的完整链路流程图
2. 项目实际调用的 `trpc.group/trpc-go/trpc-agent-go` 组件与封装位置

框架版本：`trpc.group/trpc-go/trpc-agent-go v1.13.0`（`backend/go.mod:8`）。
业务侧统一通过 `internal/ai/agentrt` 与 `internal/ai/llm` 两个包接入框架，其余模块只依赖 `internal/port` 定义的接口。

---

## 一、Agent 运行完整链路

### 1.1 端到端流程图

```mermaid
flowchart TD
    A["POST /api/sessions/{id}/chat"] --> B["中间件链<br/>authResolver 写入 tenantctx + authctx"]
    B --> C["handleChat<br/>会话归属校验 / Reserve 占用 / 建立 SSE"]
    C --> D["Orchestrator.Chat"]
    D --> E["resolveConfigs<br/>解析工作区与模型配置"]
    E --> F["guard.Inspect 敏感词拦截"]
    F -->|不可用 或 命中| G["安全回复 / 错误提示<br/>persistAssistant → finishRun"]
    F -->|通过| H["matcher.Match QA 直答"]
    H -->|命中| I["QA 回复<br/>persistAssistant → finishRun"]
    H -->|未命中| J["runRAG"]
    J --> K["查询改写（可选）<br/>rewrite → llm.Complete → model.Model"]
    K --> L["kb.Search 混合检索<br/>HashEmbedder + 本地/外部知识库"]
    L --> M["重排（可选）<br/>rerank → llm.Complete → model.Model"]
    M --> N["阈值过滤 topK<br/>buildSources / buildInstruction"]
    N --> O["agentrt.Runtime.Run"]
    O --> P["校验 tenantctx.ID 非空"]
    P --> Q["llm.Factory.Create<br/>kind=mock → MockModel<br/>kind=openai → model/openai.New"]
    Q --> R["tools.Build(req.ToolNames)<br/>+ awaitreply.New()<br/>可选 WithSkills / WithToolSets(MCP)"]
    R --> S["llmagent.New<br/>WithModel / WithInstruction / WithGenerationConfig<br/>WithTools / WithMaxLLMCalls(6) / WithEnableParallelTools"]
    S --> T["appName = tenantctx.AgentAppName(appName, tenantID)<br/>runner.NewRunner(appName, agent, WithSessionService)"]
    T --> U["runner.Run → 返回 <-chan *event.Event"]
    U --> V["Orchestrator 消费事件流"]
    V --> W{"事件类型"}
    W -->|evt.IsPartial| X["拼接文本 → SSE delta"]
    W -->|ToolCalls| Y["记录工具调用 → SSE tool / 识别 awaitreply → interrupt"]
    W -->|RoleTool| Z["记录工具结果 → SSE tool"]
    W -->|evt.Error| AA["记录 run.error"]
    W -->|完整事件| AB["写入 agent.event 框架事件<br/>提取 Usage 元信息"]
    X --> AC["流结束：persistAssistant<br/>保存 layer/sources/toolCalls/model/usage"]
    Y --> AC
    Z --> AC
    AA --> AC
    AB --> AC
    AC --> AD["更新会话状态<br/>awaitUser → awaiting_user<br/>cancelled → interrupted<br/>否则 active"]
    AD --> AE["finishRun → SSE done<br/>释放 running 占用"]
```

### 1.2 框架内部运行示意（llmagent 循环）

以下过程发生在 `Runtime.Run` 调用 `runner.Run` 之后，由框架驱动；项目侧只负责注入组件与消费事件。

```mermaid
sequenceDiagram
    participant O as Orchestrator
    participant RT as agentrt.Runtime
    participant RN as runner.Runner
    participant LA as llmagent.LLMAgent
    participant M as model.Model
    participant TS as session.Service (SQLite)
    participant T as tool.Tool / ToolSet

    O->>RT: Run(runCtx, RunRequest)
    RT->>RT: factory.Create → model.Model
    RT->>RT: tools.Build + awaitreply.New / Skills / MCP ToolSets
    RT->>RN: NewRunner(appName, agent, WithSessionService)
    RT->>RN: Run(ctx, userID, sessionID, NewUserMessage, WithStream(true))
    RN->>TS: GetSession / CreateSession
    RN->>LA: 执行本轮运行
    loop 最多 MaxLLMCalls 次
        LA->>M: GenerateContent(Request{Stream:true})
        M-->>LA: 流式 Response（Delta / 完整消息）
        alt 模型返回 ToolCalls
            LA->>T: 并行调用工具（function / awaitreply / Skill / MCP）
            T-->>LA: 工具结果（RoleTool 消息）
            LA->>M: 携带工具结果继续生成
        else 模型返回最终回答 或 awaitreply 追问
            LA-->>RN: 完成
        end
        LA-->>RN: event.Event 流式事件
    end
    RN->>TS: AppendEvent（持久化智能体事件与会话状态）
    RN-->>RT: <-chan *event.Event
    RT-->>O: 透传事件通道，结束后 Close
```

### 1.3 关键分支说明

| 环节 | 说明 |
| --- | --- |
| 敏感词 / QA 命中 | 不进入 Agent，直接持久化 `assistant_message`（`layer=sensitive` / `qa`）并结束。 |
| 查询改写 | `ws.EnableRewrite` 为真时触发；`mode=llm` 使用 `llm.Complete` 调用同一个 `model.Model`，失败降级为启发式。 |
| 重排 | `ws.EnableRerank` 且候选数 > 1 时触发；`mode=llm` 同样经 `llm.Complete`，失败降级为关键词重排。 |
| 工具 | 由工作区 `EnabledTools` 勾选，始终追加 `awaitreply` 内置工具；工具执行依赖由 `ToolDeps` 按会话注入。 |
| Skill | `configs/skills/*/SKILL.md` 经 `skill.NewFSRepository` 加载，按 `EnabledSkills` 过滤后 `WithSkills` 挂载。 |
| MCP | `configs/mcp.json` 经 `mcp.NewMCPToolSet` 连接并缓存，按 `EnabledMCP` 以 `WithToolSets` 挂载。 |
| 追问中断 | 模型调用 `awaitreply` 工具时，编排层置 `awaitUser=true`，持久化后发 `interrupt` 事件，会话置为 `awaiting_user`，下一轮自动 `resumed=true`。 |
| 取消生成 | `POST /api/sessions/{id}/cancel` 取消 `runCtx`，事件流停止，编排层保存部分回复并把会话置为 `interrupted`。 |
| 并发保护 | 同一会话同一时刻只允许一个 `Runtime.Run`，否则返回 409。 |

---

## 二、调用的 tRPC-Agent-Go 组件

### 2.1 组件总表

| 框架包 | 使用的符号 / 类型 | 封装位置 | 作用 |
| --- | --- | --- | --- |
| `agent` | `agent.WithRequestID`、`agent.WithStream` | `internal/ai/agentrt/runtime.go` | 传给 `runner.Run` 的运行选项（请求 ID、流式输出）。 |
| `agent/llmagent` | `llmagent.New`、`llmagent.Option`、`WithModel`、`WithInstruction`、`WithGenerationConfig`、`WithTools`、`WithMaxLLMCalls`、`WithEnableParallelTools`、`WithSkills`、`WithToolSets` | `internal/ai/agentrt/runtime.go` | 构建 LLM Agent「customer-service-agent」，注入模型、指令、生成参数、工具、Skill、MCP。 |
| `runner` | `runner.NewRunner`、`runner.WithSessionService`、`Run`、`Close` | `internal/ai/agentrt/runtime.go` | 驱动一次流式智能体运行，取回事件通道；每次运行结束关闭 runner。 |
| `model` | `model.Model`、`model.Request`、`model.Response`、`model.Message`、`model.Choice`、`model.Usage`、`model.Info`、`model.GenerationConfig`、`model.NewUserMessage`、`model.NewAssistantMessage`、`model.NewRequest`、`model.RoleSystem` / `RoleUser` / `RoleAssistant` / `RoleTool` | `internal/ai/llm/*.go`、`internal/service/chat/orchestrator.go`、`internal/service/chat/events.go`、`internal/port/service.go` | 模型抽象与消息/响应数据结构；`port.ModelFactory` 直接返回 `model.Model`。 |
| `model/openai` | `openai.New`、`openai.WithBaseURL`、`openai.WithAPIKey` | `internal/ai/llm/factory.go` | OpenAI 兼容协议的真实模型接入。 |
| `tool` | `tool.Tool`、`tool.ToolSet` | `internal/ai/agentrt/tools.go`、`mcp.go`、`runtime.go` | 工具与工具集接口。 |
| `tool/function` | `function.NewFunctionTool`、`function.WithName`、`function.WithDescription` | `internal/ai/agentrt/tools.go` | 用 Go 函数 + `jsonschema` tag 构建 5 个内置工具：知识库检索、订单查询、创建工单、转人工、生成会话报告。 |
| `tool/awaitreply` | `awaitreply.New()`、`awaitreply.ToolName` | `internal/ai/agentrt/runtime.go`、`internal/service/chat/orchestrator.go` | 内置追问工具；编排层据此识别模型发起的追问并触发 `interrupt`。 |
| `tool/mcp` | `mcp.ConnectionConfig`、`mcp.NewMCPToolSet`、`(*mcp.ToolSet).Init` / `Close` | `internal/ai/agentrt/mcp.go` | 按 `configs/mcp.json` 连接 stdio / sse / streamable MCP 服务并缓存工具集。 |
| `skill` | `skill.Repository`、`skill.Summary`、`skill.NewFSRepository`、`skill.NewFilteredRepository` | `internal/ai/agentrt/skills.go` | 从文件系统加载 Skill，并按工作区启用列表过滤。 |
| `session` | `session.Service`、`session.Key`、`session.UserKey`、`session.Session`、`session.StateMap`、`session.Option`、`session.Options`、`session.SummaryOption`、`session.ErrNilSession`、`session.StateAppPrefix` / `StateUserPrefix`、`(*Session).ApplyEventFiltering` / `UpdateUserSession` / `SetState` | `internal/store/sqlite/agent_session_service.go` | 项目自行实现 `session.Service`，基于 SQLite 持久化会话、事件与 app/user/session 三级状态。 |
| `event` | `event.Event` | `internal/ai/agentrt/runtime.go`、`internal/service/chat/orchestrator.go`、`events.go`、`internal/store/sqlite/agent_session_service.go` | 智能体运行的流式事件载体，编排层消费并转为 SSE 与事件日志。 |

### 2.2 项目对框架接口的自定义实现

| 框架接口 | 项目实现 | 说明 |
| --- | --- | --- |
| `model.Model` | `llm.MockModel`（`internal/ai/llm/mock_model.go`） | 内置演示模型，读取系统提示词中的知识库资料，按字符块流式输出，零密钥离线跑通全链路。 |
| `session.Service` | `sqlite.AgentSessionService`（`internal/store/sqlite/agent_session_service.go`） | 完整实现会话增删查、事件追加、应用/用户/会话状态读写；会话摘要相关方法为空实现。只存储 `Response != nil && !IsPartial` 的完整事件。 |

### 2.3 装配位置

在 `internal/app/app.go` 中完成组装：

```text
llm.NewFactory(cfg)                                        // 模型工厂
agentrt.NewToolRegistry()                                  // 内置工具注册表
agentrt.NewSkillCatalog(configs/skills)                    // Skill 目录
agentrt.NewMCPManager(configs/mcp.json)                    // MCP 服务管理
sqlite.NewAgentSessionService(store)                       // session.Service 实现
agentrt.NewRuntime(cfg.AppName, sessions, factory,
    tools, skills, mcp, logger)                            // 运行时
chat.NewOrchestrator(..., runtime, ...)                    // 编排器
```

### 2.4 未使用的框架能力

- 框架自带的 session 存储实现（内存 / Redis 等）
- 多智能体编排（workflow / graph / chain 等）
- A2A 协议相关组件（`trpc-a2a-go` 仅作为间接依赖出现）
- `trpc-mcp-go` 仅由 `tool/mcp` 间接引入，项目代码未直接引用

---

## 三、相关文件索引

| 内容 | 文件 |
| --- | --- |
| Agent 运行时封装 | `backend/internal/ai/agentrt/runtime.go` |
| 内置工具（tool/function） | `backend/internal/ai/agentrt/tools.go` |
| Skill 加载（skill） | `backend/internal/ai/agentrt/skills.go` |
| MCP 工具集（tool/mcp） | `backend/internal/ai/agentrt/mcp.go` |
| 模型工厂（model/openai） | `backend/internal/ai/llm/factory.go` |
| Mock 模型（实现 model.Model） | `backend/internal/ai/llm/mock_model.go` |
| 非流式模型调用 | `backend/internal/ai/llm/complete.go` |
| 会话服务（实现 session.Service） | `backend/internal/store/sqlite/agent_session_service.go` |
| 对话编排与事件消费 | `backend/internal/service/chat/orchestrator.go` |
| 事件摘要与落库 | `backend/internal/service/chat/events.go` |
| 依赖装配 | `backend/internal/app/app.go` |
| 后端启动与 Chat 链路 | `docs/backend-core-flows.md` |
