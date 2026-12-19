# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## 项目概览

云杉 AI 客服：Go 后端（Go 1.27，纯 Go SQLite 驱动 `modernc.org/sqlite`，无需 CGO）+ Vue 3 / Vite 前端，对话运行时基于 `trpc-agent-go`。默认内置 Mock 模型，无 API Key 即可离线跑通全流程。完整接口、环境变量与功能说明见 `README.md`，启动与 Chat 请求链路见 `docs`。

## 常用命令

根目录有 `Makefile`：

```bash
make dev        # 并行启动后端 :8080 与前端 :5173（默认目标）
make backend    # 仅后端：cd backend && go run ./cmd/server
make frontend   # 仅前端：cd frontend && npm run dev（缺 node_modules 会自动安装）
make build      # 构建前端 dist + 后端 bin/server
make test       # cd backend && go test ./...
make install    # go mod download + npm install
```

单独操作：

```bash
# 单测（在 backend/ 下）
go test ./... -v
go test ./internal/service/guard -run TestInspectBlocksSensitiveWords -v   # 单个包/单个测试
go test ./internal/api/... -count=1

# 前端（frontend/，无测试与 lint 脚本）
npm run dev
npm run build
```

默认端口：后端 `:8080`，前端 `:5173`，Vite 将 `/api` 代理到 `127.0.0.1:8080`。生产模式下后端检测到 `frontend/dist/index.html` 会自动托管静态资源并做 SPA 回退。SQLite 数据在 `backend/data/app.db`。演示账号与企业见 `README.md`（`SEED_DEMO=false` 可关闭演示数据）。

## 后端架构

- **组合根**：`backend/internal/app/app.go` 按顺序打开存储、构造各模块并组装 `api.Server`；`cmd/server/main.go` 负责配置加载与信号处理。仓储通过 `internal/port` 接口依赖倒置，换存储需实现 `internal/port` 接口并改 `app.go` 的装配。
- **目录**：`internal/domain`（纯实体与校验）、`internal/store/sqlite`（仓储 + schema 迁移）、`internal/api`（HTTP/SSE 处理器与中间件）、`internal/service/*`（auth/tenancy/chat/workspace/modelconfig/knowledge/qa/guard/report）、`internal/ai/*`（`agentrt` 运行时与 Tool/Skill/MCP、`llm` 模型工厂与 Mock、`rag/rewrite`、`rag/rerank`）、`internal/bootstrap`（种子数据与租户初始化）、`internal/ctxutil`（`authctx`/`tenantctx`）、`internal/pkg`（日志、`trace`、`httpx`、`singleflight` 等）。
- **对话管线**（`internal/service/chat/orchestrator.go`）严格顺序：敏感词拦截（失败关闭）→ QA 精确/模糊直答 → RAG/Agent 生成（查询改写 → 混合检索 → 可选重排 → LLM/Agent 流式）。命中即返回；同一会话并发对话返回 409。
- **配置解析顺序**（`chat/events.go`）：工作区「会话指定 → 租户默认 → `domain.FallbackWorkspace()` 内存兜底」；模型「会话指定 → 工作区指定 → 租户默认 → 内置兜底」。工作区没有 `is_default` 字段，`GetDefault` 取租户下 `created_at` 最早的工作区；新建会话不传 `workspaceId` 时绑定的就是它。工作区承载系统提示词、模型、温度/TopP/MaxTokens、TopK、相关度阈值、改写/重排开关、知识库范围、Tool/Skill/MCP 开关。
- **事件双通道**：所有事件写入同一张 `events` 表，用 `channel` 区分。`client`（用户/客服消息、追问、报告卡片）由 `/sessions/{id}/messages` 返回，前端据此回放消息；`framework`（`guard.*`、`qa.*`、`rag.*`、`agent.*`、`run.*` 及 tRPC 框架事件）只在事件日志/报告中读取。`assistant_message` 的 `payload.layer`（`sensitive`/`qa`/`rag`/`error`）持久化并作为每条回复的来源标签；SSE `stage` 事件只是前端流式过程中的实时轨迹，不随消息回放恢复。
- **SSE**：`POST /api/sessions/{id}/chat`，事件类型 `session`、`stage`、`delta`、`tool`、`message`、`interrupt`、`error`、`done`。生成被取消或模型追问时保存状态，下一轮消息自动 `resumed=true` 续跑。
- **Agent 运行时**（`internal/ai/agentrt`）：封装 `trpc-agent-go` 的 `llmagent + runner`，会话按「应用名@租户ID」隔离；内置 Tool 与 `configs/skills/*/SKILL.md`、`configs/mcp.json`（stdio/sse/streamable）按工作区勾选启用。
- **知识库/QA/敏感词缓存**：均按租户惰性加载，通过 `tenant_data_versions` 触发器递增的版本号感知跨实例写入（`internal/store/sqlite/version_repo.go` 与 `internal/pkg/singleflight`）。

## 多租户与安全约束

- **租户只由登录令牌推导**：鉴权中间件校验 `Authorization: Bearer <token>` 后写入 `tenantctx`/`authctx`；客户端传的 `X-Tenant-ID` 会被忽略。
- 除 `tenants`、`users`、`auth_tokens`、`agent_*` 外的业务表都带 `tenant_id`，SQL 层通过 `tenantID(ctx)` 强制过滤；数据库触发器拒绝空 `tenant_id` 写入。新增业务表或查询必须遵守同一模式，并在 `tenant_guard_test.go` / `tenant_isolation_test.go` 覆盖。
- 会话、事件、报告按 `user_id` 校验归属，跨用户/跨企业访问统一返回 404；企业信息仅本企业可见，且仅 `owner` 可修改。
- 登录/注册有单实例内存限流（返回 429 与 `Retry-After`）；模型 API Key 用 AES-256-GCM 加密落库（`enc:v1:` 前缀，密钥来自 `DATA_ENCRYPTION_KEY`），接口只返回 `hasApiKey`；令牌与密码只存哈希。
- 删除前引用检查：模型被工作区引用、知识库被工作区/会话引用、工作区被会话引用时返回 409。工作区创建/更新会校验模型、知识库与 Tool/Skill/MCP 名称是否存在。
- **迁移纪律**：结构变更只能向 `internal/store/sqlite/db.go` 末尾的迁移列表追加新版本，已执行版本不再重复执行（`schema_migrations` 记录）。

## 初始化与种子数据

- 种子配置在 `backend/configs/`（`faq/qa.json`、`knowledge/*.md`、`sensitive_words.txt`、`skills/*/SKILL.md`、`mcp.json`）。
- `SEED_DEMO=true` 时启动会创建演示企业/账号并初始化数据；注册新企业时 `bootstrap.Provisioner.Provision` 自动建管理员默认工作区、模型、知识库与 FAQ，初始化标记支持失败重试（`provisioning_repo.go`，启动时 `RetryPending`）。

## 前端架构

- 无路由，单页状态驱动：`frontend/src/App.vue` 根据 `state.authUser` 切换登录页与主工作台；`stores/app.js` 集中管理登录态、会话/消息、流式状态与设置抽屉，`api/client.js` 封装 JSON 请求、令牌注入与 SSE 解析。
- 主界面左侧 `SessionSidebar.vue`，中间 `ChatPanel.vue`（消息列表 + `StageTrace` 实时阶段 + `Composer`）。工作区/模型/知识库/事件日志都在 `SettingsDrawer.vue` 抽屉页签内；进入工作区配置的入口是对话页头部的「工作区设置」按钮。修改工作区后需点「应用到当前会话」才会改当前会话的 `workspaceId`。
- 历史消息回放依赖 `assistant_message.payload`（`layer`、`model`、`sources`、`toolCalls` 等）；`state.stages` 在切换会话时清空，不持久化。
- 时间格式化工具在 `src/utils/format.js`，文案与枚举（`LAYER_META`、`EVENT_TYPE_LABELS`、`DEFAULT_WORKSPACE` 等）集中在 `src/constants/index.js`，全局样式在 `src/styles/main.css`。
