// 轻量状态管理：集中维护登录态、会话、消息、流式状态与设置面板状态。
import { reactive } from 'vue'
import { api, downloadReport, getToken, setToken, setUnauthorizedHandler, streamChat } from '../api/client'
import { SSE_EVENTS } from '../constants'

export const state = reactive({
  authReady: false,
  authUser: null,
  tenants: [],
  currentTenantId: '',
  currentTenant: null,
  userId: '',
  ready: false,
  sessions: [],
  currentSession: null,
  messages: [],
  capabilities: { tools: [], skills: [], mcp: [], rewriteModes: [], rerankModes: [] },
  streaming: false,
  stages: [],
  pendingQuestion: '',
  settingsOpen: false,
  settingsTab: 'model',
  toasts: [],
  eventChannel: 'framework',
  events: [],
  activeStream: null,
  dialog: null
})

let dialogResolver = null

function openDialog(config) {
  if (dialogResolver) {
    const previous = dialogResolver
    dialogResolver = null
    previous(state.dialog?.type === 'prompt' ? null : false)
  }
  state.dialog = config
  return new Promise((resolve) => {
    dialogResolver = resolve
  })
}

// confirmDialog 返回 Promise<boolean>，替代浏览器原生 confirm。
export function confirmDialog({ title = '请确认', message = '', confirmText = '确定', cancelText = '取消', danger = true } = {}) {
  return openDialog({ type: 'confirm', title, message, confirmText, cancelText, danger })
}

// promptDialog 返回 Promise<string|null>，取消时为 null，替代浏览器原生 prompt。
export function promptDialog({ title = '请输入', message = '', defaultValue = '', placeholder = '', confirmText = '确定', cancelText = '取消', required = true } = {}) {
  return openDialog({ type: 'prompt', title, message, defaultValue, placeholder, confirmText, cancelText, required, danger: false })
}

export function resolveDialog(result) {
  const resolve = dialogResolver
  dialogResolver = null
  state.dialog = null
  if (resolve) resolve(result)
}

let toastSeed = 0

export function toast(message, tone = 'info') {
  const id = ++toastSeed
  state.toasts.push({ id, message, tone })
  setTimeout(() => {
    const idx = state.toasts.findIndex((t) => t.id === id)
    if (idx >= 0) state.toasts.splice(idx, 1)
  }, 3600)
}

function eventToMessage(evt) {
  if (evt.type === 'user_message') {
    return { id: `e${evt.seq}`, role: 'user', content: evt.content, createdAt: evt.createdAt }
  }
  if (evt.type === 'assistant_message') {
    return {
      id: `e${evt.seq}`,
      role: 'assistant',
      content: evt.content,
      payload: evt.payload || {},
      createdAt: evt.createdAt
    }
  }
  if (evt.type === 'report') {
    return {
      id: `e${evt.seq}`,
      role: 'system',
      kind: 'report',
      content: evt.content,
      payload: evt.payload || {},
      createdAt: evt.createdAt
    }
  }
  return null
}

export const actions = {
  // boot 恢复登录态：有令牌则拉取当前用户，随后加载工作区数据。
  async boot() {
    if (state.authReady) return
    try {
      if (getToken()) {
        const res = await api.me()
        this.applyIdentity(res)
      }
    } catch {
      // 令牌失效时 401 回调会清理登录态，这里无需额外处理。
      this.resetAuth()
    }
    state.authReady = true
    if (state.authUser) {
      await this.loadWorkspace()
    }
  },

  // applyIdentity 同步当前用户与所属企业。
  applyIdentity(res) {
    const user = res.user || null
    const tenant = res.tenant || null
    state.authUser = user
    state.userId = user ? user.id : ''
    state.currentTenant = tenant
    state.currentTenantId = tenant ? tenant.id : ''
    state.tenants = tenant ? [tenant] : []
  },

  async login(username, password) {
    const res = await api.login({ username, password })
    await this.afterAuth(res)
  },

  async register(payload) {
    const res = await api.register(payload)
    await this.afterAuth(res)
  },

  async afterAuth(res) {
    setToken(res.token)
    this.applyIdentity(res)
    state.authReady = true
    await this.loadWorkspace()
  },

  async logout() {
    try {
      await api.logout()
    } catch {
      // 令牌可能已失效，忽略登出接口错误，直接清理本地状态。
    }
    setToken('')
    this.resetAuth()
  },

  // resetAuth 清理登录态与所有租户内缓存。
  resetAuth() {
    state.authUser = null
    state.authReady = true
    state.userId = ''
    state.tenants = []
    state.currentTenant = null
    state.currentTenantId = ''
    state.sessions = []
    state.currentSession = null
    state.messages = []
    state.stages = []
    state.pendingQuestion = ''
    state.events = []
    state.ready = false
    state.settingsOpen = false
    if (dialogResolver) {
      const resolve = dialogResolver
      dialogResolver = null
      state.dialog = null
      resolve(false)
    }
  },

  // loadWorkspace 加载登录后可用的会话与能力配置。
  async loadWorkspace() {
    await Promise.all([this.loadSessions(), this.loadCapabilities()])
    if (state.sessions.length > 0) {
      await this.selectSession(state.sessions[0].id)
    } else {
      await this.createSession()
    }
    state.ready = true
  },

  // refreshTenant 重新拉取当前企业信息（改名后刷新统计）。
  async refreshTenant() {
    if (!state.currentTenantId) return
    const tenant = await api.getTenant(state.currentTenantId)
    state.currentTenant = tenant
    state.tenants = [tenant]
  },

  async loadSessions() {
    const res = await api.listSessions()
    state.sessions = res.items || []
  },

  async loadCapabilities() {
    try {
      state.capabilities = await api.capabilities()
    } catch (err) {
      toast(err.message, 'error')
    }
  },

  async createSession() {
    const session = await api.createSession({ title: '新会话' })
    state.sessions.unshift(session)
    await this.selectSession(session.id)
    return session
  },

  async selectSession(id) {
    if (state.streaming) {
      await this.cancel()
    }
    const [session, messages] = await Promise.all([api.getSession(id), api.listMessages(id)])
    state.currentSession = session
    state.messages = (messages.items || []).map(eventToMessage).filter(Boolean)
    state.stages = []
    state.pendingQuestion = session.pendingQuestion || ''
    state.events = []
  },

  async refreshSession() {
    if (!state.currentSession) return
    try {
      const session = await api.getSession(state.currentSession.id)
      state.currentSession = session
      state.pendingQuestion = session.pendingQuestion || ''
      const idx = state.sessions.findIndex((s) => s.id === session.id)
      if (idx >= 0) state.sessions[idx] = session
    } catch {
      // 忽略刷新失败，保证对话不中断
    }
  },

  async deleteSession(id) {
    await api.deleteSession(id)
    state.sessions = state.sessions.filter((s) => s.id !== id)
    if (state.currentSession?.id === id) {
      state.currentSession = null
      state.messages = []
      if (state.sessions.length > 0) {
        await this.selectSession(state.sessions[0].id)
      } else {
        await this.createSession()
      }
    }
  },

  async renameSession(id, title) {
    const updated = await api.updateSession(id, { title })
    const idx = state.sessions.findIndex((s) => s.id === id)
    if (idx >= 0) state.sessions[idx] = updated
    if (state.currentSession?.id === id) state.currentSession = updated
  },

  async sendMessage(text) {
    const content = String(text || '').trim()
    if (!content || state.streaming || !state.currentSession) return
    const sessionId = state.currentSession.id
    state.stages = []
    state.pendingQuestion = ''
    state.messages.push({
      id: `local-${Date.now()}`,
      role: 'user',
      content,
      createdAt: new Date().toISOString()
    })
    const placeholder = {
      id: 'streaming',
      role: 'assistant',
      content: '',
      payload: { layer: 'rag', sources: [], toolCalls: [] },
      pending: true
    }
    state.messages.push(placeholder)
    state.streaming = true

    const ensurePlaceholder = () => {
      let target = state.messages.find((m) => m.id === 'streaming')
      if (!target) {
        target = { id: 'streaming', role: 'assistant', content: '', payload: { layer: 'rag' }, pending: true }
        state.messages.push(target)
      }
      return target
    }

    const stream = streamChat(sessionId, content, {
      [SSE_EVENTS.SESSION]: (data) => {
        if (state.currentSession) {
          state.currentSession.status = data.status
          if (data.title) state.currentSession.title = data.title
        }
        if (data.resumed) {
          state.messages.push({
            id: `notice-${Date.now()}`,
            role: 'system',
            kind: 'notice',
            content: `已恢复上一轮中断的会话${data.pendingQuestion ? `，继续追问：${data.pendingQuestion}` : ''}`,
            createdAt: new Date().toISOString()
          })
        }
      },
      [SSE_EVENTS.STAGE]: (data) => {
        const existing = state.stages.find((s) => s.stage === data.stage)
        if (existing) Object.assign(existing, data)
        else state.stages.push({ ...data })
      },
      [SSE_EVENTS.DELTA]: (data) => {
        const target = ensurePlaceholder()
        target.content += data.content || ''
      },
      [SSE_EVENTS.TOOL]: (data) => {
        const target = ensurePlaceholder()
        target.payload.toolCalls = target.payload.toolCalls || []
        target.payload.toolCalls.push(data)
      },
      [SSE_EVENTS.MESSAGE]: (data) => {
        const target = ensurePlaceholder()
        target.id = data.id
        target.content = data.content
        target.payload = data.payload || {}
        target.pending = false
        target.createdAt = data.createdAt
      },
      [SSE_EVENTS.INTERRUPT]: (data) => {
        state.pendingQuestion = data.question || ''
      },
      [SSE_EVENTS.DONE]: async () => {
        state.streaming = false
        const leftover = state.messages.find((m) => m.id === 'streaming')
        if (leftover && !leftover.content) {
          leftover.content = '（本轮未产生回复）'
          leftover.pending = false
        }
        await this.refreshSession()
        await this.loadSessions()
        if (state.settingsOpen && state.settingsTab === 'events') {
          await this.loadEvents()
        }
      },
      [SSE_EVENTS.ERROR]: (data) => {
        toast(data.message || '对话失败', 'error')
      }
    })
    state.activeStream = stream
    try {
      await stream.promise
    } catch (err) {
      if (err.name !== 'AbortError') toast(err.message || '对话连接中断', 'error')
    } finally {
      state.streaming = false
      state.activeStream = null
      const leftover = state.messages.find((m) => m.id === 'streaming')
      if (leftover && !leftover.content) {
        leftover.content = '（本轮未产生回复）'
        leftover.pending = false
      }
      await this.refreshSession()
    }
  },

  async cancel() {
    if (!state.currentSession) return
    try {
      await api.cancelChat(state.currentSession.id)
    } catch {
      // 忽略
    }
    state.streaming = false
    state.activeStream?.controller?.abort()
  },

  async loadEvents() {
    if (!state.currentSession) return
    const channel = state.eventChannel === 'all' ? '' : state.eventChannel
    const res = await api.listEvents(state.currentSession.id, channel)
    state.events = res.items || []
  },

  async generateReport() {
    if (!state.currentSession) return null
    const report = await api.generateReport(state.currentSession.id)
    const res = await api.listMessages(state.currentSession.id)
    state.messages = (res.items || []).map(eventToMessage).filter(Boolean)
    toast('报告已生成，可点击下载', 'success')
    return report
  },

  async downloadReport(filename) {
    try {
      await downloadReport(filename)
    } catch (err) {
      toast(err.message || '报告下载失败', 'error')
    }
  },

  openSettings(tab = 'model') {
    state.settingsOpen = true
    state.settingsTab = tab
    if (tab === 'events') this.loadEvents()
  }
}

// 任意请求返回 401 时，清理登录态并回到登录页。
setUnauthorizedHandler(() => actions.resetAuth())
