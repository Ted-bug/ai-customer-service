<script setup>
import { onMounted, ref } from 'vue'
import { actions, state, toast } from '../stores/app'
import { EVENT_TYPE_LABELS } from '../constants'
import { formatDateTime, formatJSON, shortId } from '../utils/format'

const loading = ref(false)

async function load() {
  loading.value = true
  try {
    await actions.loadEvents()
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    loading.value = false
  }
}

async function changeChannel(channel) {
  state.eventChannel = channel
  await load()
}

onMounted(load)
</script>

<template>
  <div class="section">
    <div class="section-title">
      <span>事件记录（按会话 ID 组装）</span>
      <button class="btn sm" :disabled="loading" @click="load">刷新</button>
    </div>
    <div class="hint" style="margin-bottom: 10px">
      C 端展示消息与 tRPC-Agent-Go 框架事件分通道记录，切换视图互不影响；共 {{ state.events.length }} 条。
    </div>
    <div style="display: flex; gap: 6px; margin-bottom: 12px">
      <button
        class="btn sm"
        :class="{ primary: state.eventChannel === 'framework' }"
        @click="changeChannel('framework')"
      >
        框架事件
      </button>
      <button
        class="btn sm"
        :class="{ primary: state.eventChannel === 'client' }"
        @click="changeChannel('client')"
      >
        C 端消息
      </button>
      <button class="btn sm" :class="{ primary: state.eventChannel === 'all' }" @click="changeChannel('all')">
        全部
      </button>
    </div>
    <div class="event-list">
      <div v-for="event in state.events" :key="event.seq" class="event-item" :class="event.channel">
        <div class="event-head">
          <strong>{{ EVENT_TYPE_LABELS[event.type] || event.type }}</strong>
          <span>#{{ event.seq }} · {{ formatDateTime(event.createdAt) }}</span>
        </div>
        <div v-if="event.content" style="margin-top: 6px; font-size: 12px; color: var(--text-soft)">
          {{ event.content.slice(0, 160) }}
        </div>
        <details v-if="event.payload && Object.keys(event.payload).length" style="margin-top: 6px">
          <summary style="font-size: 11px; color: var(--text-muted); cursor: pointer">查看负载</summary>
          <pre class="event-payload">{{ formatJSON(event.payload) }}</pre>
        </details>
        <div class="event-head" style="margin-top: 6px">
          <span>{{ event.channel }} · {{ shortId(event.requestId) || '无请求 ID' }}</span>
        </div>
      </div>
      <div v-if="!state.events.length" class="empty-tip">暂无事件记录，先发送一条消息试试。</div>
    </div>
  </div>
</template>
