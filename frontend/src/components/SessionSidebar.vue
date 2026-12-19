<script setup>
import { computed } from 'vue'
import { ROLE_META, SESSION_STATUS_META } from '../constants'
import { actions, confirmDialog, promptDialog, state, toast } from '../stores/app'
import { formatTime } from '../utils/format'

const roleMeta = computed(() => ROLE_META[state.authUser?.role] || ROLE_META.member)

async function createSession() {
  try {
    await actions.createSession()
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function removeSession(event, session) {
  event.stopPropagation()
  const confirmed = await confirmDialog({
    title: '删除会话',
    message: `确定删除会话「${session.title || '新会话'}」吗？该操作会同时清除会话事件，且无法恢复。`,
    confirmText: '删除会话'
  })
  if (!confirmed) return
  try {
    await actions.deleteSession(session.id)
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function renameSession(session) {
  if (session.id !== state.currentSession?.id) return
  const next = await promptDialog({
    title: '重命名会话',
    message: '输入新的会话标题',
    defaultValue: session.title || '',
    placeholder: '例如：退款咨询',
    confirmText: '保存'
  })
  if (next === null || !next || next === session.title) return
  try {
    await actions.renameSession(session.id, next)
  } catch (err) {
    toast(err.message, 'error')
  }
}

function statusTone(status) {
  return SESSION_STATUS_META[status]?.tone || 'teal'
}

async function logout() {
  const confirmed = await confirmDialog({
    title: '退出登录',
    message: '退出后需要重新登录才能继续使用。',
    confirmText: '退出登录',
    danger: false
  })
  if (!confirmed) return
  await actions.logout()
}
</script>

<template>
  <aside class="sidebar">
    <div class="brand">
      <div class="brand-logo">❄</div>
      <div>
        <div class="brand-name">云杉 AI 客服</div>
        <div class="brand-sub">RAG · 多轮对话 · 多租户</div>
      </div>
    </div>

    <div class="tenant-switch">
      <div class="tenant-switch-head">
        <span>当前企业</span>
        <button class="tenant-manage" @click="actions.openSettings('tenant')">企业信息</button>
      </div>
      <div class="tenant-current">
        <strong>{{ state.currentTenant?.name || '加载中…' }}</strong>
        <span>{{ state.currentTenant?.code || '-' }}</span>
      </div>
    </div>

    <div class="sidebar-actions">
      <button class="btn-new" @click="createSession">＋ 新建会话</button>
    </div>

    <div class="sidebar-label">会话列表 · {{ state.sessions.length }}</div>

    <div class="session-list">
      <button
        v-for="session in state.sessions"
        :key="session.id"
        class="session-item"
        :class="{ active: session.id === state.currentSession?.id }"
        @click="actions.selectSession(session.id)"
        @dblclick="renameSession(session)"
      >
        <span class="session-title">
          <i class="dot" :class="statusTone(session.status)"></i>
          <span>{{ session.title || '新会话' }}</span>
        </span>
        <span class="session-meta">
          <em>{{ session.lastMessage || '暂无消息' }}</em>
          <span>{{ formatTime(session.updatedAt) }}</span>
        </span>
        <span class="session-delete" title="删除会话" @click="removeSession($event, session)">✕</span>
      </button>
      <div v-if="!state.sessions.length" class="empty-tip" style="color: #7f90aa; background: transparent; border-color: rgba(148, 163, 184, 0.25)">
        还没有会话，点击上方按钮开始
      </div>
    </div>

    <div class="sidebar-footer">
      <div class="sidebar-user">
        <div>
          <strong>{{ state.authUser?.displayName || state.authUser?.username }}</strong>
          <span class="chip teal" style="margin-left: 6px">{{ roleMeta.label }}</span>
        </div>
        <button class="btn ghost sm" @click="logout">退出登录</button>
      </div>
      <div>账号：{{ state.authUser?.username }}</div>
      <div>企业：{{ state.currentTenant?.name || '-' }}（{{ state.currentTenant?.code || '-' }}）</div>
      <div style="margin-top: 4px">双击会话标题可重命名</div>
    </div>
  </aside>
</template>
