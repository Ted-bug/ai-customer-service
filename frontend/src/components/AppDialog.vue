<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { resolveDialog, state } from '../stores/app'

const input = ref(null)
const confirmButton = ref(null)
const value = ref('')
const error = ref('')

watch(
  () => state.dialog,
  async (dialog) => {
    error.value = ''
    value.value = dialog?.defaultValue || ''
    if (!dialog) return
    await nextTick()
    if (dialog.type === 'prompt') {
      input.value?.focus()
      input.value?.select()
    } else {
      confirmButton.value?.focus()
    }
  }
)

function cancel() {
  if (!state.dialog) return
  resolveDialog(state.dialog.type === 'prompt' ? null : false)
}

function confirm() {
  const dialog = state.dialog
  if (!dialog) return
  if (dialog.type === 'prompt') {
    const text = String(value.value || '').trim()
    if (dialog.required && !text) {
      error.value = '内容不能为空'
      input.value?.focus()
      return
    }
    resolveDialog(text)
    return
  }
  resolveDialog(true)
}

function onKeydown(event) {
  if (!state.dialog) return
  if (event.key === 'Escape') {
    event.preventDefault()
    cancel()
    return
  }
  if (event.key === 'Enter' && !event.isComposing) {
    event.preventDefault()
    confirm()
  }
}

onMounted(() => window.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <Transition name="dialog">
      <div v-if="state.dialog" class="dialog-mask" @click.self="cancel">
        <div
          class="dialog"
          role="dialog"
          aria-modal="true"
          :aria-label="state.dialog.title"
          @click.stop
        >
          <div class="dialog-head">
            <span class="dialog-icon" :class="{ danger: state.dialog.danger }">
              <svg
                v-if="state.dialog.danger"
                viewBox="0 0 24 24"
                width="18"
                height="18"
                fill="none"
                stroke="currentColor"
                stroke-width="1.8"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"></path>
                <path d="M12 9v4"></path>
                <path d="M12 17h.01"></path>
              </svg>
              <svg
                v-else
                viewBox="0 0 24 24"
                width="18"
                height="18"
                fill="none"
                stroke="currentColor"
                stroke-width="1.8"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <circle cx="12" cy="12" r="9"></circle>
                <path d="M12 16v-4"></path>
                <path d="M12 8h.01"></path>
              </svg>
            </span>
            <div class="dialog-copy">
              <h3 class="dialog-title">{{ state.dialog.title }}</h3>
              <p v-if="state.dialog.message" class="dialog-message">{{ state.dialog.message }}</p>
            </div>
          </div>

          <div v-if="state.dialog.type === 'prompt'" class="dialog-field">
            <input
              ref="input"
              v-model="value"
              :placeholder="state.dialog.placeholder"
              maxlength="64"
              @input="error = ''"
            />
            <span v-if="error" class="dialog-error">{{ error }}</span>
          </div>

          <div class="dialog-actions">
            <button class="btn" @click="cancel">{{ state.dialog.cancelText || '取消' }}</button>
            <button
              ref="confirmButton"
              class="btn"
              :class="state.dialog.danger ? 'danger-solid' : 'primary'"
              @click="confirm"
            >
              {{ state.dialog.confirmText || '确定' }}
            </button>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
