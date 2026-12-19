<script setup>
import { nextTick, ref, watch } from 'vue'
import { QUICK_PROMPTS } from '../constants'
import { actions, state } from '../stores/app'

const input = ref('')
const textarea = ref(null)
const showPrompts = ref(true)

function resize() {
  const el = textarea.value
  if (!el) return
  el.style.height = 'auto'
  el.style.height = `${Math.min(el.scrollHeight, 160)}px`
}

async function submit() {
  const text = input.value.trim()
  if (!text || state.streaming) return
  input.value = ''
  showPrompts.value = false
  await nextTick()
  resize()
  await actions.sendMessage(text)
}

function onKeydown(event) {
  if (event.key === 'Enter' && !event.shiftKey) {
    event.preventDefault()
    submit()
  }
}

function usePrompt(prompt) {
  input.value = prompt
  nextTick(() => {
    resize()
    textarea.value?.focus()
  })
}

async function stop() {
  await actions.cancel()
}

watch(input, resize)
</script>

<template>
  <div class="composer-wrap">
    <div class="composer">
      <div v-if="showPrompts && !state.streaming" class="quick-prompts">
        <button v-for="prompt in QUICK_PROMPTS" :key="prompt" class="quick-prompt" @click="usePrompt(prompt)">
          {{ prompt }}
        </button>
      </div>
      <div class="composer-row">
        <textarea
          ref="textarea"
          v-model="input"
          rows="1"
          placeholder="描述你的问题，Enter 发送，Shift + Enter 换行…"
          :disabled="state.streaming"
          @keydown="onKeydown"
        ></textarea>
        <button v-if="state.streaming" class="btn-send stop" title="中断生成" @click="stop">■</button>
        <button v-else class="btn-send" title="发送" :disabled="!input.trim()" @click="submit">➤</button>
      </div>
      <div class="composer-tip">
        <span>分层回复：敏感词拦截 → QA 直答 → 知识库 RAG</span>
        <span>{{ input.length }} 字</span>
      </div>
    </div>
  </div>
</template>
