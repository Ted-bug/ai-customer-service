<script setup>
import { computed } from 'vue'
import { state } from '../stores/app'
import { STAGE_LABELS, STAGE_ORDER, STAGE_STATUSES, STAGE_STATUS_LABELS } from '../constants'

const items = computed(() => {
  const map = new Map(state.stages.map((s) => [s.stage, s]))
  return STAGE_ORDER.map((key) => {
    const stage = map.get(key)
    let tone = 'idle'
    if (!stage) {
      tone = 'idle'
    } else if (stage.status === STAGE_STATUSES.RUNNING) {
      tone = 'active'
    } else if (stage.status === STAGE_STATUSES.BLOCKED || stage.status === STAGE_STATUSES.MISS || stage.status === STAGE_STATUSES.FAILED) {
      tone = 'block'
    } else if (stage.status === STAGE_STATUSES.PASSED) {
      tone = 'done'
    } else if (stage.status === STAGE_STATUSES.HIT) {
      tone = 'done'
    }
    return {
      key,
      label: STAGE_LABELS[key],
      tone,
      detail: stage?.detail || '',
      status: STAGE_STATUS_LABELS[stage?.status] || '待处理'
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
