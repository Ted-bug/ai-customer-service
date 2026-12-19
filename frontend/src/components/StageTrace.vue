<script setup>
import { computed } from 'vue'
import { state } from '../stores/app'

const STAGE_LABELS = {
  guard: '敏感词拦截',
  qa: 'QA 直答',
  rag: '知识库 RAG'
}

const STATUS_LABELS = {
  running: '处理中',
  passed: '通过',
  blocked: '已拦截',
  hit: '命中',
  miss: '未命中'
}

const items = computed(() => {
  const order = ['guard', 'qa', 'rag']
  const map = new Map(state.stages.map((s) => [s.stage, s]))
  return order.map((key) => {
    const stage = map.get(key)
    let tone = 'idle'
    if (!stage) {
      tone = 'idle'
    } else if (stage.status === 'running') {
      tone = 'active'
    } else if (stage.status === 'blocked' || stage.status === 'miss') {
      tone = 'block'
    } else if (stage.status === 'passed') {
      tone = 'done'
    } else if (stage.status === 'hit') {
      tone = 'done'
    }
    return {
      key,
      label: STAGE_LABELS[key],
      tone,
      detail: stage?.detail || '',
      status: STATUS_LABELS[stage?.status] || '待处理'
    }
  })
})
</script>

<template>
  <div v-if="state.streaming || state.stages.length" class="stage-trace">
    <span
      v-for="item in items"
      :key="item.key"
      class="stage-pill"
      :class="item.tone"
      :title="item.detail"
    >
      <span>{{ item.label }}</span>
      <strong v-if="item.status !== '待处理'">{{ item.status }}</strong>
      <i v-else class="typing" style="padding: 0"><i></i></i>
    </span>
  </div>
</template>
