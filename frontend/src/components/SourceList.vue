<script setup>
import { ref } from 'vue'

defineProps({
  sources: { type: Array, default: () => [] }
})

const open = ref(false)
</script>

<template>
  <details v-if="sources.length" class="source-box" :open="open" @toggle="open = $event.target.open">
    <summary>参考来源 · {{ sources.length }} 条</summary>
    <div v-for="source in sources" :key="source.index" class="source-item">
      <span class="source-index">{{ source.index }}</span>
      <div>
        <strong style="font-size: 12px">{{ source.title }}</strong>
        <div style="margin-top: 2px">{{ source.snippet }}</div>
        <div style="margin-top: 2px; color: var(--text-muted)">
          相关度 {{ (source.score * 100).toFixed(1) }}%
          <span v-if="source.origin"> · {{ source.origin === 'external' ? '第三方知识库' : '本地知识库' }}</span>
        </div>
      </div>
    </div>
  </details>
</template>
