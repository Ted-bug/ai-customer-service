// 全局常量：集中管理文案、颜色与枚举，避免组件内散落魔法值。
export const APP_NAME = '云杉 AI 客服'
// 登录令牌存储键。令牌仅用于演示环境，生产建议改为 HttpOnly Cookie。
export const AUTH_TOKEN_KEY = 'aics.auth.token'

export const TENANT_STATUS_META = {
  active: { label: '启用', tone: 'teal' },
  disabled: { label: '停用', tone: 'rose' }
}

export const ROLE_META = {
  owner: { label: '企业管理员', tone: 'teal' },
  member: { label: '普通成员', tone: 'slate' }
}

export const LAYER_META = {
  sensitive: { label: '敏感词拦截', tone: 'rose' },
  qa: { label: 'QA 直答', tone: 'amber' },
  rag: { label: '知识库 RAG', tone: 'teal' },
  error: { label: '生成失败', tone: 'slate' }
}

export const SESSION_STATUS_META = {
  active: { label: '进行中', tone: 'teal' },
  awaiting_user: { label: '等待补充', tone: 'amber' },
  interrupted: { label: '已中断', tone: 'rose' }
}

// 对话 SSE 事件名，与后端 domain/sse.go 保持一致。
export const SSE_EVENTS = {
  SESSION: 'session',
  STAGE: 'stage',
  DELTA: 'delta',
  TOOL: 'tool',
  MESSAGE: 'message',
  INTERRUPT: 'interrupt',
  ERROR: 'error',
  DONE: 'done'
}

// 管线阶段名，对应 stage 事件 payload.stage。
export const STAGE_NAMES = {
  GUARD: 'guard',
  QA: 'qa',
  RAG: 'rag'
}

// 管线阶段展示顺序。
export const STAGE_ORDER = [STAGE_NAMES.GUARD, STAGE_NAMES.QA, STAGE_NAMES.RAG]

// 阶段状态，对应 stage 事件 payload.status。
export const STAGE_STATUSES = {
  RUNNING: 'running',
  PASSED: 'passed',
  BLOCKED: 'blocked',
  FAILED: 'failed',
  HIT: 'hit',
  MISS: 'miss'
}

export const STAGE_LABELS = {
  [STAGE_NAMES.GUARD]: '敏感词拦截',
  [STAGE_NAMES.QA]: 'QA 直答',
  [STAGE_NAMES.RAG]: '知识库 RAG'
}

export const STAGE_STATUS_LABELS = {
  [STAGE_STATUSES.RUNNING]: '处理中',
  [STAGE_STATUSES.PASSED]: '通过',
  [STAGE_STATUSES.BLOCKED]: '已拦截',
  [STAGE_STATUSES.FAILED]: '失败',
  [STAGE_STATUSES.HIT]: '命中',
  [STAGE_STATUSES.MISS]: '未命中'
}

export const EVENT_TYPE_LABELS = {
  'pipeline.start': '开始处理',
  'pipeline.resume': '中断恢复',
  'guard.passed': '敏感词通过',
  'guard.blocked': '敏感词拦截',
  'qa.hit': 'QA 命中',
  'qa.miss': 'QA 未命中',
  'rag.rewrite': '查询改写',
  'rag.retrieve': '知识检索',
  'rag.rerank': '检索重排',
  'rag.miss': '知识未命中',
  'agent.run': 'Agent 启动',
  'agent.event': '框架事件',
  'agent.tool_call': '工具调用',
  'agent.tool_result': '工具结果',
  'agent.interrupt': '中断追问',
  'run.done': '处理完成',
  'run.error': '处理异常',
  'run.cancelled': '生成中断',
  'report.generated': '报告生成',
  user_message: '用户消息',
  assistant_message: '客服消息',
  system_notice: '系统提示',
  interrupt: '中断追问',
  report: '报告卡片'
}

export const QUICK_PROMPTS = [
  '退款怎么申请？',
  'S3 音箱怎么配网？',
  '你们多久能发货？',
  '帮我生成这次会话的报告'
]

export const DEFAULT_WORKSPACE = {
  name: '新工作区',
  description: '',
  systemPrompt: '',
  modelConfigId: '',
  temperature: 0.3,
  topP: 0.9,
  maxTokens: 2048,
  topK: 4,
  ragThreshold: 0.22,
  enableRewrite: true,
  rewriteMode: 'heuristic',
  enableRerank: true,
  rerankMode: 'keyword',
  knowledgeBaseIds: [],
  enabledTools: [],
  enabledSkills: [],
  enabledMcp: []
}
