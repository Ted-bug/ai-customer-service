<script setup>
defineProps({
  items: { type: Array, default: () => [] }
})

function text(item) {
  if (item.type === 'call') {
    return `调用 ${item.name}${item.arguments ? ` · ${item.arguments}` : ''}`
  }
  if (item.type === 'result') {
    return `${item.name} 返回结果`
  }
  return `${item.name || '工具'} · ${item.status || ''}`
}
</script>

<template>
  <div v-if="items.length" class="tool-list">
    <div v-for="(item, index) in items" :key="index" class="tool-item">
      <span>🛠</span>
      <code>{{ text(item) }}</code>
    </div>
  </div>
</template>
