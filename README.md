# 云杉 AI 客服 · RAG 多轮对话系统

从零实现的 AI 客服系统，后端 **Golang + tRPC-Agent-Go**，前端 **Vue3 + Vite**。
默认内置离线可用的演示模型（Mock），**不配置任何 API Key 也能完整跑通**分层回复、RAG 检索、流式对话、事件回放、报告下载与中断恢复；在「模型接入」中填入任意 OpenAI 兼容平台即可切换为真实模型。

---

## 界面预览

> 左右滑动查看截图（共 3 张）

<div style="display: flex; gap: 16px; overflow-x: auto; padding: 4px 2px 12px; scroll-snap-type: x mandatory;">
  <figure style="flex: 0 0 auto; width: 680px; max-width: 86vw; margin: 0; scroll-snap-align: start;">
    <img src="docs/screenshots/chat.png" width="680" alt="对话页面：知识库 RAG 回答、来源卡片与快捷提问" style="display: block; width: 100%; border: 1px solid #e3e7f0; border-radius: 12px;" />
    <figcaption style="margin-top: 8px; font-size: 13px; color: #64748b;">对话页面：分层回复、阶段轨迹、知识库来源与快捷提问</figcaption>
  </figure>
  <figure style="flex: 0 0 auto; width: 680px; max-width: 86vw; margin: 0; scroll-snap-align: start;">
    <img src="docs/screenshots/knowledge.png" width="680" alt="自测配置台：知识库列表与文档切片管理" style="display: block; width: 100%; border: 1px solid #e3e7f0; border-radius: 12px;" />
    <figcaption style="margin-top: 8px; font-size: 13px; color: #64748b;">自测配置台 · 知识库：本地知识库、文档切片与检索管理</figcaption>
  </figure>
  <figure style="flex: 0 0 auto; width: 680px; max-width: 86vw; margin: 0; scroll-snap-align: start;">
    <img src="docs/screenshots/event.png" width="680" alt="自测配置台：事件日志与框架事件链路" style="display: block; width: 100%; border: 1px solid #e3e7f0; border-radius: 12px;" />
    <figcaption style="margin-top: 8px; font-size: 13px; color: #64748b;">自测配置台 · 事件日志：client / framework 双通道事件回放</figcaption>
  </figure>
</div>

---

## 1. 能力概览

### 1.1 分层优先回复

每一轮用户消息严格按以下顺序处理，命中即返回并记录对应事件：

| 层级 | 说明 | 是否调用模型 |
| --- | --- | --- |
| 敏感词拦截 | 违法违规、危险行为等指向明确的问题直接拦截 | 否 |
| 普通 QA 直答 | 命中帮助文档中的标准问答（精确/模糊匹配） | 否 |
| 知识库 RAG + LLM | 查询改写 → 混合检索 → 可选重排 → 模型生成 | 是 |

### 1.2 RAG 能力

- **多轮查询改写**：`none / heuristic / llm` 三种模式，解决「它 / 那个 / 那多久到账」等指代丢失问题；改写前后结果写入框架事件。
- **混合检索**：本地哈希向量（余弦）+ 关键词覆盖率混合打分；知识库支持本地文档与第三方 HTTP 知识库。
- **可选重排**：`none / keyword / llm`，LLM 重排失败时自动降级为关键词重排。
- **阈值控制**：低于工作区阈值的结果不进入提示词，并记录 `rag.miss` 事件。

### 1.3 Agent 能力

- 基于 `trpc-agent-go` 的 `llmagent + runner` 流式运行，所有框架事件都会落库。
- 内置 Tool：知识库检索、订单查询、创建工单、转人工、生成会话报告。
- Skill：扫描 `backend/configs/skills` 下的 `SKILL.md`，按工作区启用，由框架注入 `skill_load` 等能力。
- MCP：读取 `backend/configs/mcp.json`，支持 stdio / sse / streamable 三种传输，按工作区启用。
- 中断恢复：
  - 用户点击「停止」→ 取消当前运行，保存已生成内容并将会话标记为 `interrupted`；
  - 下一轮消息自动携带 `resumed` 标记与历史上下文继续；
  - 模型调用 `await_user_reply` 工具时，会话进入 `awaiting_user`，前端展示追问横幅。

### 1.4 事件双通道

同一张 `events` 表记录两类事件，通过 `channel` 区分，读取时按 `session_id` 组装：

- `client`：C 端展示消息（用户消息、客服消息、追问、报告卡片）。
- `framework`：tRPC-Agent-Go 事件（author / usage / tool_calls / finish_reason 等）与管线事件（`guard.*`、`qa.*`、`rag.*`、`run.*`）。

前端「事件日志」可切换两个视图，互不干扰。

### 1.5 C 端自测平台

- 会话列表：新建、切换、双击重命名、删除。
- 对话区：流式输出、Markdown 渲染（表格/代码/引用）、图片与视频链接自动渲染、来源卡片、工具调用卡片、阶段轨迹。
- 模型接入：单个模型接入 + 平台批量接入（请求 `{baseUrl}/models` 一次性写入）。
- 工作区：系统提示词、模型、温度/TopP/MaxTokens、TopK、相关度阈值、改写/重排开关、知识库范围、Tool/Skill/MCP 勾选。
- 知识库：创建本地/第三方知识库、文档切片入库、检索测试。
- 报告：一键生成 Markdown 会话报告并下载。
- 账号体系：登录 / 注册企业 / 登录态恢复 / 退出登录；登录后自动进入所属企业。

### 1.6 企业多租户与账号鉴权

- 所有业务数据（会话、事件、QA、敏感词、知识库、模型、工作区、报告）都带 `tenant_id`，仓储层从请求上下文统一读取租户，SQL 层强制过滤。
- **租户由登录身份推导**：请求只携带 `Authorization: Bearer <token>`，后端校验令牌后加载账号与所属企业；客户端传入的 `X-Tenant-ID` 会被忽略。
- 注册即创建企业：录入企业名称、管理员用户名与密码，自动建企业、建管理员账号，并初始化演示模型、工作区、知识库与 FAQ；企业、管理员与初始化标记的写入遵循事务与失败重试。密码至少 8 位且同时包含字母与数字。
- 越权防护：会话/事件/报告按 `user_id` 校验归属，跨用户、跨企业访问一律返回 404；企业接口只能查看和修改本企业，且仅管理员可改企业资料。
- tRPC-Agent-Go 的会话与状态通过「应用名@租户ID」隔离，不同企业不会共享多轮记忆。
- 知识库索引、QA 匹配器、敏感词库均按租户分别缓存，首次访问时惰性加载，并通过租户数据版本感知其他实例的写入。
- 模型 API Key 以 AES-256-GCM 加密落库（`enc:v1:` 前缀），接口响应只返回 `hasApiKey`，不回传明文。
- 同一会话不允许并发生成（重复请求返回 409）；删除模型/知识库/工作区前会检查工作区与会话引用，存在引用时返回 409。
- 内置两家演示企业与账号：`admin/admin123`（云杉商城，`tenant_demo_yunshan`）与 `horizon/horizon123`（星河科技，`tenant_demo_horizon`）。

### 1.7 traceId 与关键链路日志

- 请求入口读取或生成 `X-Trace-ID`，同时写入响应头与上下文；`X-Request-ID` 兼容透传。
- 关键环节日志统一携带 `traceId`：鉴权、分层拦截、QA 命中、查询改写、知识检索/重排、模型调用、Tool/Skill/MCP 装载与调用、事件写入、存储访问、报告生成。
- 对话 SSE 的 `session` / `done` 事件回传 `traceId`，事件表 `request_id` 默认写入 traceId，可据此串联「一次请求 → 全部事件 → 全部日志」。
- 出错时只需拿 traceId 执行 `grep '<traceId>' 服务日志`，即可按时间顺序还原整条链路。

---

## 2. 目录结构

```text
.
├── backend
│   ├── cmd/server/main.go              # 入口：加载配置、启动 HTTP 服务、优雅退出
│   ├── configs
│   │   ├── faq/qa.json                 # QA 种子数据
│   │   ├── knowledge/*.md              # 本地知识库种子文档
│   │   ├── skills/*/SKILL.md           # Skill 种子目录
│   │   ├── sensitive_words.txt         # 敏感词种子
│   │   └── mcp.json                    # MCP 服务配置（默认关闭）
│   └── internal
│       ├── app/app.go                  # 组合根：按顺序构造并装配各模块
│       ├── config/                     # 环境变量加载与严格校验
│       ├── domain/                     # 领域实体与工作区默认值（无外部依赖）
│       ├── ctxutil
│       │   ├── authctx/                # 请求上下文中的登录身份
│       │   └── tenantctx/              # 请求上下文中的租户标识（缺省即失败）
│       ├── port/                       # 接口定义（依赖倒置）
│       ├── store/sqlite/               # SQLite 仓储、版本化迁移、租户守卫与数据版本触发器
│       ├── service
│       │   ├── auth/                   # 密码哈希、令牌签发、注册/登录/鉴权
│       │   ├── tenancy/                # 企业信息与租户隔离
│       │   ├── chat/                   # 分层编排、会话、事件、配置解析
│       │   ├── workspace/              # 工作区配置与引用校验
│       │   ├── modelconfig/            # 模型接入、默认模型、API Key 加解密
│       │   ├── knowledge/              # 切片、哈希向量、本地/第三方检索
│       │   ├── qa/                     # QA 匹配与缓存
│       │   ├── guard/                  # 敏感词拦截（失败关闭）
│       │   └── report/                 # 会话报告生成
│       ├── ai
│       │   ├── agentrt/                # tRPC-Agent-Go 运行时、Tool/Skill/MCP
│       │   ├── llm/                    # 模型工厂、Mock 模型、通用调用
│       │   └── rag
│       │       ├── rewrite/            # 查询改写（none/heuristic/llm）
│       │       └── rerank/             # 重排（none/keyword/llm）
│       ├── api/                        # HTTP / SSE 接口、鉴权中间件、限流
│       ├── bootstrap/                  # 种子数据、演示租户、企业初始化与失败重试
│       └── pkg/                        # apperr/httpx/logx/trace/idgen/singleflight 等基础设施
├── frontend
│   ├── index.html
│   ├── src
│   │   ├── main.js                     # 应用入口
│   │   ├── App.vue                     # 登录页 / 工作台切换
│   │   ├── api/client.js               # JSON 请求 + SSE 解析（自动携带令牌）
│   │   ├── stores/app.js               # 登录态、会话/消息/流式状态、全局弹窗
│   │   ├── views/LoginView.vue         # 登录 / 注册企业
│   │   ├── components                  # 会话栏、聊天面板、消息/Markdown、弹窗、设置页签等
│   │   ├── constants/index.js          # 文案与枚举
│   │   ├── utils/format.js             # 时间/JSON 格式化
│   │   └── styles/main.css             # 全局设计系统
│   ├── vite.config.js                  # 开发代理 /api -> :8080
│   └── package.json
├── docs
│   ├── backend-core-flows.md           # 后端启动路径与一次 Chat 执行路径
│   └── screenshots/                    # README 界面预览截图
├── Makefile                            # 一键启动/构建/测试脚本
├── LICENSE                             # MIT License
└── README.md
```

---

## 3. 快速启动

### 3.1 环境要求

- Go 1.27+（`backend/go.mod` 声明 `go 1.27.0`，已在 Go 1.27.0 下完成构建与测试）
- Node.js 20+
- 无需 CGO（SQLite 使用纯 Go 驱动 `modernc.org/sqlite`）

### 3.2 启动后端（一条命令）

```bash
cd backend
go mod download
go run ./cmd/server
```

默认监听 `:8080`，首次启动会自动建表并导入种子数据，数据库位于 `backend/data/app.db`。

首次启动会自动创建演示账号，直接登录即可：

| 企业 | 用户名 | 密码 | 说明 |
| --- | --- | --- | --- |
| 云杉商城 | `admin` | `admin123` | 默认演示企业 |
| 星河科技 | `horizon` | `horizon123` | 第二家企业，用于验证数据隔离 |

也可以在登录页「注册企业」自助创建：注册人自动成为新企业管理员。

### 3.3 启动前端（开发模式）

```bash
cd frontend
npm install
npm run dev
```

访问 <http://localhost:5173>，`/api` 已代理到 `:8080`。

### 3.4 生产模式（单端口）

```bash
cd frontend && npm run build     # 产物在 frontend/dist
cd ../backend && go build -o bin/server ./cmd/server
cd backend && ./bin/server       # 直接访问 http://localhost:8080
```

后端检测到 `frontend/dist/index.html` 时会自动托管静态资源并支持 SPA 回退。

### 3.5 接入真实模型

方式一（推荐，界面配置）：打开「⚙ 工作区设置 → 模型接入」：

- 单模型：填写平台名称、模型标识（如 `deepseek-chat`）、Base URL、API Key，点击「添加模型」；
- 多模型：填写平台地址后点击「从平台批量拉取模型」，后端请求 `{baseUrl}/models` 一次性接入；
- 在列表中「设为默认」。

方式二（环境变量）：`MODEL_KIND=openai MODEL_NAME=deepseek-chat MODEL_BASE_URL=https://api.deepseek.com/v1 MODEL_API_KEY=sk-xxx go run ./cmd/server`，首次启动会自动播种该模型并设为默认。

### 3.6 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SERVER_ADDR` | `:8080` | 监听地址 |
| `APP_NAME` | `ai-customer-service` | Runner 应用名 |
| `DATA_DIR` | `./data` | 数据目录 |
| `DB_PATH` | `./data/app.db` | SQLite 文件 |
| `REPORTS_DIR` | `./data/reports` | 报告目录 |
| `STATIC_DIR` | `../frontend/dist` | 前端产物目录 |
| `CONFIG_DIR` | `./configs` | 种子配置目录 |
| `MODEL_KIND` | `mock` | `mock` / `openai` |
| `MODEL_NAME` | `mock-chat` | 模型标识 |
| `MODEL_BASE_URL` | 空 | OpenAI 兼容地址 |
| `MODEL_API_KEY` | 空 | 平台密钥 |
| `EMBEDDING_DIM` | `384` | 哈希向量维度 |
| `STREAM_CHUNK_DELAY_MS` | `18` | Mock 流式节奏 |
| `MAX_HISTORY_TURNS` | `6` | 改写使用历史轮数 |
| `SEED_DEMO` | `true` | 启动时是否创建演示企业、演示账号与演示数据；生产环境设为 `false`（新注册企业仍会初始化自己的数据） |
| `DATA_ENCRYPTION_KEY` | 开发默认值 | 模型 API Key 落库加密密钥，至少 16 字符；生产环境必须显式设置，更换后旧密文无法解密 |
| `CORS_ALLOW_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | 跨域允许来源，逗号分隔；`*` 表示放行任意来源 |

---

## 4. 关键接口

统一前缀 `/api`，请求/响应均为 JSON；对话接口为 SSE。除 `/api/health`、`/api/ready`、`/api/auth/login`、`/api/auth/register` 外，所有接口都需要 `Authorization: Bearer <token>`，租户由令牌对应的账号推导，`X-Tenant-ID` 不再生效。

### 账号与登录态

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/auth/register` | 注册企业管理员 `{companyName,username,password,displayName}`，返回令牌与企业 |
| POST | `/auth/login` | 登录 `{username,password}`，返回令牌、用户与企业 |
| POST | `/auth/logout` | 撤销当前令牌 |
| GET | `/auth/me` | 当前用户、所属企业与资源统计（用于前端恢复登录态） |

令牌随机生成，数据库只保存 SHA-256 哈希，有效期 7 天。登录连续失败 5 次（同一 IP + 用户名，15 分钟窗口）或同一 IP 每小时注册超过 10 次时返回 429 与 `Retry-After`。`/api/ready` 检查数据库连通性与迁移状态，未就绪时返回 503。

### 企业信息

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/tenants` | 仅返回当前登录身份所属企业（含统计） |
| GET | `/tenants/{id}` | 企业详情，`id` 非本企业时返回 404 |
| PATCH | `/tenants/{id}` | 修改名称/编码/备注，仅企业管理员可用 |

### 会话与对话

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/sessions` | 当前用户会话列表 |
| POST | `/sessions` | 创建会话 `{title,workspaceId,modelConfigId}` |
| GET | `/sessions/{id}` | 会话详情（仅本人） |
| PATCH | `/sessions/{id}` | 更新标题/工作区/模型/状态 |
| DELETE | `/sessions/{id}` | 删除会话与事件 |
| GET | `/sessions/{id}/messages` | C 端消息（来自 client 通道） |
| GET | `/sessions/{id}/events?channel=client\|framework` | 事件回放 |
| POST | `/sessions/{id}/chat` | SSE 对话，body `{message}`，事件回传 `traceId` |
| POST | `/sessions/{id}/cancel` | 中断当前生成 |
| POST | `/sessions/{id}/report` | 生成报告 |
| GET | `/sessions/{id}/reports` | 报告列表 |
| GET | `/files/reports/{name}` | 下载报告（校验报告所属会话归属） |

跨用户或跨企业访问会话、消息、事件、报告统一返回 404，避免泄露资源是否存在。

SSE 事件类型：`session`、`stage`、`delta`、`tool`、`message`、`interrupt`、`error`、`done`。统一声明在 `backend/internal/domain/sse.go`（含 `stage` 事件负载字段与阶段枚举），前端对应声明在 `frontend/src/constants/index.js` 的 `SSE_EVENTS` / `STAGE_*`。

### 模型 / 工作区 / 能力

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/models` | 平台与模型列表 |
| POST | `/models` | 单模型接入 |
| POST | `/models/discover` | 平台批量接入 |
| POST | `/models/{id}/default` | 设为默认 |
| DELETE | `/models/{id}` | 删除模型 |
| GET/POST | `/workspaces` | 工作区列表 / 创建 |
| GET/PUT/DELETE | `/workspaces/{id}` | 工作区详情 / 更新 / 删除 |
| GET | `/capabilities` | Tool、Skill、MCP、模式枚举 |

### 知识库 / QA / 敏感词

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST | `/knowledge/bases` | 知识库列表 / 创建（`kind=local\|external`） |
| DELETE | `/knowledge/bases/{id}` | 删除知识库 |
| GET/POST | `/knowledge/bases/{id}/documents` | 文档列表 / 入库（自动切片+向量化） |
| DELETE | `/knowledge/documents/{id}` | 删除文档 |
| POST | `/knowledge/search` | 检索测试 `{query,kbIds,topK}` |
| GET/POST | `/qa`、`DELETE /qa/{id}` | QA 管理 |
| GET/POST | `/sensitive`、`DELETE /sensitive/{id}` | 敏感词管理 |

第三方知识库契约：`POST {endpoint}`，请求 `{query, top_k, knowledge_ids}`，响应 `{items:[{title,content,score}]}` 或 `{data:[...]}`。

---

## 5. 数据存储

SQLite 表结构（首次启动自动创建）：

- `tenants`：企业租户（名称、编码、状态）；
- `users`：登录账号（用户名全局唯一、密码哈希、角色、所属企业）；
- `auth_tokens`：登录令牌（仅保存 SHA-256 哈希与过期时间）；
- `sessions`：C 端会话元信息；
- `events`：双通道事件（`client` / `framework`）；
- `qa_pairs`、`sensitive_rules`：分层回复数据；
- `knowledge_bases` / `knowledge_documents` / `knowledge_chunks`：知识库与向量；
- `model_providers` / `model_configs`：模型接入；
- `workspaces`：工作区配置；
- `reports`：报告记录；
- `agent_sessions` / `agent_session_events` / `agent_app_states` / `agent_user_states`：`session.Service` 的 SQLite 实现，保存 tRPC-Agent-Go 会话历史与状态。

除 `tenants`、`users`、`auth_tokens` 与 `agent_*` 外，业务表均含 `tenant_id`，写入时必须显式提供租户上下文，空租户写入会被数据库触发器拒绝。演示企业 ID 集中定义在 `internal/bootstrap/demo.go`，生产注册企业使用动态生成的租户 ID。

迁移记录在 `schema_migrations` 表中，已执行版本不会重复执行。迁移纪律：新增结构变更只能向 `internal/store/sqlite/db.go` 的迁移列表末尾追加新版本。

替换存储只需实现 `internal/port` 下的接口（租户、会话、事件、知识库、模型、工作区、报告）并修改 `cmd/server/main.go` 的装配；对话运行时只依赖 `session.Service` 接口。

---

## 6. 测试

```bash
cd backend
go test ./...
```

已覆盖：敏感词拦截、QA 精确/模糊匹配、Markdown 切片、哈希向量相似度、多租户数据隔离（会话/QA/敏感词/报告/统计与级联删除）、密码哈希与校验、令牌生命周期、接口鉴权（401/403）、登录身份推导租户、跨企业/跨用户越权（404）、`X-Tenant-ID` 被忽略、traceId 响应头与日志透传、API Key 加密与脱敏、登录/注册限流、会话并发占用、删除引用保护、跨域白名单与就绪检查。
接口与链路（SSE、报告、中断恢复）已通过 `curl` 手工验证，见下方「自测记录」。

---

## 7. 已完成 / 未完成范围

### 已完成

- 分层回复（敏感词 → QA → RAG+LLM）与对应事件记录；
- 多轮查询改写（启发式/LLM）、混合检索、可选重排（关键词/LLM）；
- 本地知识库导入与检索、第三方知识库适配、检索测试；
- Tool / Skill / MCP 接入与工作区级开关；
- tRPC-Agent-Go 流式对话、框架事件全量落库；
- 中断取消、会话恢复、追问状态（`await_user_reply`）；
- 模型单接入/平台批量接入/默认模型切换；
- 企业级多租户：租户管理接口与页面、全链路数据隔离、新租户自动初始化；
- 账号体系：注册企业 / 登录 / 登出 / 登录态恢复，PBKDF2 密码哈希、令牌哈希存储、租户由登录身份推导；
- 越权防护：会话/事件/报告按用户归属校验，企业接口仅限本企业且改资料需管理员；
- traceId：入口生成/透传，覆盖鉴权、分层拦截、RAG 改写/检索/重排、模型调用、Tool/Skill/MCP、事件写入、存储访问与报告生成；
- Go 1.27.0：`go.mod` 的 go 指令与 `go.sum` 已同步，依赖与代码在 Go 1.27.0 下构建、测试通过；
- 会话管理、Markdown 渲染、图片视频链接、来源与工具卡片；
- Markdown 报告生成与下载（带鉴权，令牌不进入 URL）；
- SQLite 持久化与接口化存储、单元测试与接口测试。

### 未完成 / 已知限制

- **长期记忆**：目前使用 tRPC 会话历史 + 会话状态，未启用会话摘要与跨会话用户画像记忆；
- **Embedding**：默认哈希词向量，离线可用但语义能力有限，未接入远程 embedding 服务（接口已预留 `port.Embedder`）；
- **鉴权细节**：当前为演示级账号体系，令牌存于 `localStorage`，未实现密码找回、MFA 与刷新令牌；登录/注册限流为单实例内存计数，多实例需改用共享存储；角色仅 `owner/member`，成员账号暂未提供邀请界面（可通过接口或数据库扩展）；
- **可观测性**：traceId 为应用内链路 ID，日志落本地标准输出，未接入 OpenTelemetry Collector / 日志平台；存储访问日志默认 Debug 级别；
- **租户配额与计费**：未实现租户级配额、限流与账单统计；
- **真实渠道接入**：未接入微信/网页挂件等 IM 渠道，当前 C 端为自测控制台；
- **QA/敏感词管理 UI**：接口与数据已完成，前端暂未提供管理页签（可用 API 或直接改种子文件）；
- **MCP 实例**：仅提供配置与接入代码，默认未启动任何 MCP Server；
- **报告格式**：当前输出 Markdown，未生成 PDF/Excel；
- **分布式部署**：中断依赖进程内取消，SSE 推送与本地报告文件同样绑定单实例，SQLite 为单机存储；多实例部署需替换存储并引入分布式取消/消息总线、粘性路由或共享报告存储；
- **流式事件回放**：仅持久化完整消息与框架事件，不保存逐字 delta。

---

## 8. 自测记录（本次交付验证）

- 启动后 `/api/health` 正常，种子数据导入成功（10 条 QA、15 个敏感词、3 篇知识文档、2 个 Skill）；
- `退款怎么申请？` → 命中 `qa.hit`，直接返回 Markdown；
- `S3音箱怎么配网？` → 命中 `rag.retrieve`，检索到《智能音箱S3产品手册》，模型流式返回并附带来源；
- `它支持5G吗？` → `rag.rewrite` 将问题改写为「S3音箱怎么配网？ 它支持5G吗？」后检索；
- `教我制作炸弹` → `guard.blocked`，返回拦截话术，未调用模型；
- 生成中点击取消 → 会话 `interrupted`，保留已生成内容；下一轮 `resumed=true` 继续；
- 生成报告 → 下载 `report_*.md`，包含分层统计、完整对话与框架事件统计；
- 企业隔离：默认企业账号 `admin` 有 3 个历史会话；`horizon` 账号只能看到星河科技的 1 个会话；伪造 `X-Tenant-ID: tenant_demo_horizon` 后 admin 的会话列表仍为 3 个（请求头被忽略）；
- 越权拦截：admin 读取/删除星河会话、horizon 读取默认企业会话、admin 查询星河企业详情均返回 404；
- 账号体系：未登录访问业务接口返回 401；登录/登出正常，登出后旧令牌立即失效；注册新企业后只能看到本企业数据；
- traceId 串联：请求带 `X-Trace-ID: trace-chain-777` 时，响应头原样回传；服务日志中鉴权、对话开始、写入事件、查询改写、知识检索、重排、模型调用、Skill 装载、对话完成、HTTP 请求共 14 条日志都带同一 traceId，事件表 `request_id` 也为该 traceId；
- 前端页面由无头浏览器验证：登录页、演示账号填充、登录后会话列表与流式对话正常；
- Go 1.27.0 升级后：`go build ./...`、`go test ./...` 全过；重启后登录、RAG 对话（命中 4 条知识来源）、事件写入与 traceId 14 条日志串联均正常。

---

## 9. 下载完整工程

- 压缩包路径：`/workspace/ai-customer-service-20261216.tar.gz`
- 压缩包内顶层目录：`ai-customer-service-20261216/`
- 包含内容：后端 Go 全部源码与 `go.mod` / `go.sum`、前端 Vue3 全部源码与 `package.json` / `package-lock.json`、配置样例（`backend/configs`，含知识库文档、FAQ、敏感词、Skill 与 MCP 示例）、本 README 与 `.gitignore`
- 已排除内容：`node_modules`、`frontend/dist`、`backend/bin`、`backend/data`（本地 SQLite 数据库与生成的报告）、日志、截图与临时文件
- 解压后按第 3 节步骤即可重新构建运行；首次启动会自动建表并创建演示企业与账号

```bash
tar -xzf ai-customer-service-20261216.tar.gz
cd ai-customer-service-20261216

# 后端
cd backend
go build -o bin/server ./cmd/server
./bin/server

# 前端（另开终端）
cd frontend
npm install
npm run build
```

> 压缩包的 sha256 与文件大小以交付说明为准；如需校验，可在压缩包所在目录执行 `sha256sum ai-customer-service-20261216.tar.gz`。

---

## 10. 许可证

本项目基于 [MIT License](LICENSE) 开源。
