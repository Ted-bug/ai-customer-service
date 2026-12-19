<script setup>
import { computed } from 'vue'
import MarkdownView from './MarkdownView.vue'
import SourceList from './SourceList.vue'
import ToolCallList from './ToolCallList.vue'
import { LAYER_META } from '../constants'
import { actions } from '../stores/app'
import { formatTime } from '../utils/format'

const props = defineProps({
  message: { type: Object, required: true }
})

const isUser = computed(() => props.message.role === 'user')
const isReport = computed(() => props.message.kind === 'report')
const isNotice = computed(() => props.message.kind === 'notice')
const layer = computed(() => LAYER_META[props.message.payload?.layer] || null)
const sources = computed(() => props.message.payload?.sources || [])
const toolCalls = computed(() => props.message.payload?.toolCalls || [])
</script>

<template>
  <div v-if="isNotice" class="notice-card">
    <span>↻</span>
    <span>{{ message.content }}</span>
  </div>

  <div v-else-if="isReport" class="report-card">
    <span style="font-size: 18px">📄</span>
    <div style="flex: 1">
      <strong>{{ message.payload?.title || message.content }}</strong>
      <div style="margin-top: 2px; color: #3b5bd9">Markdown 报告已生成，可下载查看完整对话与分层统计。</div>
    </div>
    <button class="btn sm primary" @click="actions.downloadReport(message.payload?.filename)">
      下载报告
    </button>
  </div>

  <div v-else class="message-row" :class="isUser ? 'user' : 'assistant'">
    <div class="avatar" :class="isUser ? 'user' : 'assistant'">{{ isUser ? '我' : 'AI' }}</div>
    <div class="message-body">
      <div class="bubble" :class="{ pending: message.pending }">
        <template v-if="isUser">
          <div style="white-space: pre-wrap">{{ message.content }}</div>
        </template>
        <template v-else>
          <div v-if="!message.content" class="typing"><i></i><i></i><i></i></div>
          <MarkdownView v-else :content="message.content" />
          <div v-if="message.pending && message.content" class="typing"><i></i><i></i><i></i></div>
        </template>
      </div>

      <template v-if="!isUser">
        <ToolCallList :items="toolCalls" />
        <SourceList :sources="sources" />
        <div v-if="layer || message.createdAt" class="message-meta">
          <span v-if="layer" class="chip" :class="layer.tone">{{ layer.label }}</span>
          <span v-if="message.payload?.model">{{ message.payload.model }}</span>
          <span v-if="message.payload?.interrupted" class="chip rose">已中断</span>
          <span v-if="message.createdAt">{{ formatTime(message.createdAt) }}</span>
        </div>
      </template>
    </div>
  </div>
</template>
