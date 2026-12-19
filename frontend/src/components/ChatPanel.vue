<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import MessageBubble from './MessageBubble.vue'
import StageTrace from './StageTrace.vue'
import Composer from './Composer.vue'
import { api } from '../api/client'
import { actions, state, toast } from '../stores/app'
import { SESSION_STATUS_META } from '../constants'

const scroller = ref(null)
const models = ref([])
const workspaces = ref([])
const generating = ref(false)
const nearBottom = ref(true)
const showJump = ref(false)

const STICK_THRESHOLD = 80

const statusMeta = computed(() => SESSION_STATUS_META[state.currentSession?.status] || SESSION_STATUS_META.active)
const tenantName = computed(() => state.currentTenant?.name || '默认企业')
const workspaceName = computed(() => {
  const ws = workspaces.value.find((item) => item.id === state.currentSession?.workspaceId)
  return ws?.name || '默认工作区'
})
const modelName = computed(() => {
  const id = state.currentSession?.modelConfigId
  const model = models.value.find((item) => item.id === id)
  if (model) return model.name
  return models.value.find((item) => item.isDefault)?.name || '内置演示模型'
})
const awaiting = computed(
  () => state.currentSession?.status === 'awaiting_user' && Boolean(state.currentSession?.pendingQuestion)
)

async function loadMeta() {
  try {
    const [modelRes, wsRes] = await Promise.all([api.listModels(), api.listWorkspaces()])
    models.value = modelRes.models || []
    workspaces.value = wsRes.items || []
  } catch {
    // 顶部信息加载失败不阻塞对话
  }
}

function scrollToBottom(behavior = 'auto') {
  nextTick(() => {
    const el = scroller.value
    if (!el) return
    el.scrollTo({ top: el.scrollHeight, behavior })
  })
}

function handleScroll() {
  const el = scroller.value
  if (!el) return
  const distance = el.scrollHeight - el.scrollTop - el.clientHeight
  nearBottom.value = distance < STICK_THRESHOLD
  showJump.value = !nearBottom.value
}

function jumpToBottom() {
  nearBottom.value = true
  showJump.value = false
  scrollToBottom('smooth')
}

// 切换会话时回到最新消息位置。
watch(
  () => state.currentSession?.id,
  () => {
    nearBottom.value = true
    showJump.value = false
    scrollToBottom('auto')
  }
)

// 新增消息时总是滚动到底部，保证用户刚发送的问题可见。
watch(
  () => state.messages.length,
  (next, prev) => {
    if (next > prev) {
      nearBottom.value = true
      showJump.value = false
      scrollToBottom('smooth')
    }
  }
)

// 流式生成期间仅当用户原本就在底部附近时才跟随滚动，避免打断向上翻看历史。
watch(
  () => `${state.messages.map((m) => m.content?.length || 0).join(',')}|${state.stages.length}`,
  () => {
    if (nearBottom.value) scrollToBottom('auto')
  }
)

onMounted(async () => {
  await loadMeta()
  scrollToBottom('auto')
})

async function generateReport() {
  if (generating.value) return
  generating.value = true
  try {
    await actions.generateReport()
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    generating.value = false
  }
}

function openSettings(tab) {
  actions.openSettings(tab)
  if (tab === 'events') actions.loadEvents()
}
</script>

<template>
  <header class="chat-header">
    <div class="chat-title">
      <h1>{{ state.currentSession?.title || '新会话' }}</h1>
      <div class="chat-meta">
        <span class="chip" :class="statusMeta.tone">
          <i class="dot" :class="statusMeta.tone"></i>{{ statusMeta.label }}
        </span>
        <span class="chip">{{ tenantName }}</span>
        <span class="chip">{{ workspaceName }}</span>
        <span class="chip">模型 · {{ modelName }}</span>
        <span class="chip">{{ state.currentSession?.messageCount || 0 }} 条消息</span>
      </div>
    </div>
    <div class="chat-actions">
      <button class="btn sm" @click="openSettings('events')">事件日志</button>
      <button class="btn sm" :disabled="generating" @click="generateReport">生成报告</button>
      <button class="btn sm primary" @click="openSettings('workspace')">
        <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <circle cx="12" cy="12" r="3"></circle>
          <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"></path>
        </svg>
        工作区设置
      </button>
    </div>
  </header>

  <div class="messages-shell">
    <div ref="scroller" class="messages" @scroll="handleScroll">
      <div class="messages-inner">
        <section v-if="!state.messages.length" class="welcome-card">
          <span class="welcome-eyebrow">智能客服工作台</span>
          <h2>你好，我是云杉 AI 客服</h2>
          <p>
            我会按三层策略回答问题：先做敏感词拦截，再匹配成熟 QA，最后进入知识库 RAG 检索并由模型生成回答。
          </p>
          <div class="welcome-grid">
            <div class="welcome-item">
              <span class="welcome-icon tone-rose">
                <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"></path>
                </svg>
              </span>
              <div><strong>敏感词拦截</strong><span>明确违法违规问题直接拦截，不调用模型</span></div>
            </div>
            <div class="welcome-item">
              <span class="welcome-icon tone-amber">
                <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2"></polygon>
                </svg>
              </span>
              <div><strong>QA 直答</strong><span>帮助文档中的标准问答，毫秒级返回</span></div>
            </div>
            <div class="welcome-item">
              <span class="welcome-icon tone-teal">
                <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"></path>
                  <path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"></path>
                </svg>
              </span>
              <div><strong>知识库 RAG</strong><span>多轮改写 + 混合检索 + 可选重排</span></div>
            </div>
            <div class="welcome-item">
              <span class="welcome-icon tone-indigo">
                <svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M12 2 2 7l10 5 10-5-10-5z"></path>
                  <path d="m2 17 10 5 10-5"></path>
                  <path d="m2 12 10 5 10-5"></path>
                </svg>
              </span>
              <div><strong>Tool / Skill / MCP</strong><span>订单查询、工单、报告与扩展能力</span></div>
            </div>
          </div>
        </section>

      <MessageBubble v-for="message in state.messages" :key="message.id" :message="message" />

      <StageTrace />

        <div v-if="awaiting" class="interrupt-banner">
          <span>⏸</span>
          <div>
            <strong>等待你补充信息</strong>
            <div style="margin-top: 3px">{{ state.currentSession?.pendingQuestion }}</div>
          </div>
        </div>
      </div>
    </div>
    <button v-if="showJump" class="scroll-bottom" title="回到底部" @click="jumpToBottom">
      <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <path d="M12 5v14"></path>
        <path d="m19 12-7 7-7-7"></path>
      </svg>
      回到底部
    </button>
  </div>

  <Composer />
</template>
