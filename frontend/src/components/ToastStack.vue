<script setup>
import { state } from '../stores/app'
</script>

<template>
  <div class="toast-stack">
    <div v-for="item in state.toasts" :key="item.id" class="toast" :class="item.tone">
      {{ item.message }}
    </div>
  </div>
</template>
