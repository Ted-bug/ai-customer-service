// 统一 HTTP 客户端：JSON 请求 + SSE 流式对话解析。
// 所有业务请求通过 Authorization: Bearer <token> 携带登录态，租户由后端根据登录身份推导。
import { AUTH_TOKEN_KEY, SSE_EVENTS } from '../constants'

// 401 回调：由 store 注册，用于清理本地登录态并回到登录页。
let unauthorizedHandler = null

export function setUnauthorizedHandler(handler) {
  unauthorizedHandler = handler
}

export function getToken() {
  return localStorage.getItem(AUTH_TOKEN_KEY) || ''
}

export function setToken(token) {
  if (token) {
    localStorage.setItem(AUTH_TOKEN_KEY, token)
  } else {
    localStorage.removeItem(AUTH_TOKEN_KEY)
  }
}

function buildHeaders(extra = {}) {
  const headers = { 'Content-Type': 'application/json', ...extra }
  const token = getToken()
  if (token) headers.Authorization = `Bearer ${token}`
  return headers
}

function handleUnauthorized() {
  setToken('')
  if (unauthorizedHandler) unauthorizedHandler()
}

async function request(path, options = {}) {
  const { headers, ...rest } = options
  const resp = await fetch(path, {
    ...rest,
    headers: buildHeaders(headers || {})
  })
  if (resp.status === 401) {
    handleUnauthorized()
  }
  const text = await resp.text()
  let data = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = text
    }
  }
  if (!resp.ok) {
    const message = (data && data.error) || `请求失败（${resp.status}）`
    throw new Error(message)
  }
  return data
}

export const api = {
  health: () => request('/api/health'),

  // 账号体系：注册即创建企业，登录后由后端推导租户。
  login: (payload) => request('/api/auth/login', { method: 'POST', body: JSON.stringify(payload) }),
  register: (payload) => request('/api/auth/register', { method: 'POST', body: JSON.stringify(payload) }),
  logout: () => request('/api/auth/logout', { method: 'POST', body: '{}' }),
  me: () => request('/api/auth/me'),

  // 企业信息：仅能访问当前登录身份所属企业。
  listTenants: () => request('/api/tenants'),
  getTenant: (id) => request(`/api/tenants/${id}`),
  updateTenant: (id, payload) => request(`/api/tenants/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),

  listSessions: () => request('/api/sessions'),
  createSession: (payload) => request('/api/sessions', { method: 'POST', body: JSON.stringify(payload) }),
  getSession: (id) => request(`/api/sessions/${id}`),
  updateSession: (id, payload) => request(`/api/sessions/${id}`, { method: 'PATCH', body: JSON.stringify(payload) }),
  deleteSession: (id) => request(`/api/sessions/${id}`, { method: 'DELETE' }),
  listMessages: (id) => request(`/api/sessions/${id}/messages`),
  listEvents: (id, channel = '') =>
    request(`/api/sessions/${id}/events${channel ? `?channel=${channel}` : ''}`),
  cancelChat: (id) => request(`/api/sessions/${id}/cancel`, { method: 'POST', body: '{}' }),
  generateReport: (id) => request(`/api/sessions/${id}/report`, { method: 'POST', body: '{}' }),
  listReports: (id) => request(`/api/sessions/${id}/reports`),

  listModels: () => request('/api/models'),
  createModel: (payload) => request('/api/models', { method: 'POST', body: JSON.stringify(payload) }),
  discoverModels: (payload) => request('/api/models/discover', { method: 'POST', body: JSON.stringify(payload) }),
  setDefaultModel: (id) => request(`/api/models/${id}/default`, { method: 'POST', body: '{}' }),
  deleteModel: (id) => request(`/api/models/${id}`, { method: 'DELETE' }),

  listWorkspaces: () => request('/api/workspaces'),
  createWorkspace: (payload) => request('/api/workspaces', { method: 'POST', body: JSON.stringify(payload) }),
  updateWorkspace: (id, payload) => request(`/api/workspaces/${id}`, { method: 'PUT', body: JSON.stringify(payload) }),
  deleteWorkspace: (id) => request(`/api/workspaces/${id}`, { method: 'DELETE' }),

  capabilities: () => request('/api/capabilities'),

  listKnowledgeBases: () => request('/api/knowledge/bases'),
  createKnowledgeBase: (payload) => request('/api/knowledge/bases', { method: 'POST', body: JSON.stringify(payload) }),
  deleteKnowledgeBase: (id) => request(`/api/knowledge/bases/${id}`, { method: 'DELETE' }),
  listDocuments: (kbId) => request(`/api/knowledge/bases/${kbId}/documents`),
  createDocument: (kbId, payload) =>
    request(`/api/knowledge/bases/${kbId}/documents`, { method: 'POST', body: JSON.stringify(payload) }),
  deleteDocument: (id) => request(`/api/knowledge/documents/${id}`, { method: 'DELETE' }),
  searchKnowledge: (payload) => request('/api/knowledge/search', { method: 'POST', body: JSON.stringify(payload) }),

  listQA: () => request('/api/qa'),
  createQA: (payload) => request('/api/qa', { method: 'POST', body: JSON.stringify(payload) }),
  deleteQA: (id) => request(`/api/qa/${id}`, { method: 'DELETE' }),

  listSensitive: () => request('/api/sensitive'),
  createSensitive: (payload) => request('/api/sensitive', { method: 'POST', body: JSON.stringify(payload) }),
  deleteSensitive: (id) => request(`/api/sensitive/${id}`, { method: 'DELETE' })
}

// downloadReport 带登录态下载报告，避免把令牌暴露在 URL 中。
export async function downloadReport(filename) {
  const resp = await fetch(`/api/files/reports/${encodeURIComponent(filename)}`, {
    headers: buildHeaders()
  })
  if (resp.status === 401) {
    handleUnauthorized()
  }
  if (!resp.ok) {
    throw new Error(`报告下载失败（${resp.status}）`)
  }
  const blob = await resp.blob()
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  URL.revokeObjectURL(url)
}

// streamChat 发送消息并逐事件回调。返回 AbortController 便于中断。
export function streamChat(sessionId, message, handlers = {}) {
  const controller = new AbortController()
  const run = async () => {
    const resp = await fetch(`/api/sessions/${sessionId}/chat`, {
      method: 'POST',
      headers: buildHeaders(),
      body: JSON.stringify({ message }),
      signal: controller.signal
    })
    if (resp.status === 401) {
      handleUnauthorized()
    }
    if (!resp.ok || !resp.body) {
      const text = await resp.text()
      throw new Error(text || '对话请求失败')
    }
    const reader = resp.body.getReader()
    const decoder = new TextDecoder('utf-8')
    let buffer = ''
    while (true) {
      const { done, value } = await reader.read()
      if (done) break
      buffer += decoder.decode(value, { stream: true })
      const blocks = buffer.split('\n\n')
      buffer = blocks.pop() || ''
      for (const block of blocks) {
        const lines = block.split('\n')
        let event = SSE_EVENTS.MESSAGE
        const dataLines = []
        for (const line of lines) {
          if (line.startsWith('event:')) event = line.slice(6).trim()
          if (line.startsWith('data:')) dataLines.push(line.slice(5).trim())
        }
        if (!dataLines.length) continue
        let data = null
        try {
          data = JSON.parse(dataLines.join('\n'))
        } catch {
          data = dataLines.join('\n')
        }
        handlers.onEvent?.(event, data)
        if (handlers[event]) handlers[event](data)
      }
    }
  }
  const promise = run()
  return { controller, promise }
}
