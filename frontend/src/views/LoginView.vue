<script setup>
import { computed, reactive, ref } from 'vue'
import { actions, toast } from '../stores/app'
import { APP_NAME } from '../constants'

const mode = ref('login')
const loading = ref(false)
const form = reactive({
  username: '',
  password: '',
  companyName: '',
  displayName: ''
})

const isRegister = computed(() => mode.value === 'register')

function switchMode(next) {
  if (loading.value) return
  mode.value = next
}

function fillDemo(username, password) {
  mode.value = 'login'
  form.username = username
  form.password = password
}

async function submit() {
  const username = form.username.trim()
  if (!username || !form.password) {
    toast('请填写用户名与密码', 'error')
    return
  }
  if (isRegister.value && !form.companyName.trim()) {
    toast('请填写企业名称', 'error')
    return
  }
  loading.value = true
  try {
    if (isRegister.value) {
      await actions.register({
        companyName: form.companyName.trim(),
        username,
        password: form.password,
        displayName: form.displayName.trim()
      })
      toast(`企业「${form.companyName.trim()}」已创建，正在进入控制台`, 'success')
    } else {
      await actions.login(username, form.password)
      toast('登录成功', 'success')
    }
  } catch (err) {
    toast(err.message || '操作失败', 'error')
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="auth-page">
    <div class="auth-hero">
      <div class="auth-logo">❄</div>
      <h1>{{ APP_NAME }}</h1>
      <p>RAG 检索 · 多轮对话 · 企业多租户</p>
      <ul>
        <li>登录后自动进入所属企业，无需手动切换租户</li>
        <li>会话、知识库、模型与报告按企业隔离</li>
        <li>每条请求携带 traceId，可串联排查整条链路</li>
      </ul>
    </div>

    <div class="auth-card">
      <div class="auth-tabs">
        <button class="auth-tab" :class="{ active: !isRegister }" @click="switchMode('login')">登录</button>
        <button class="auth-tab" :class="{ active: isRegister }" @click="switchMode('register')">
          注册企业
        </button>
      </div>

      <div class="form-grid single">
        <label v-if="isRegister" class="field">
          <span>企业名称</span>
          <input v-model="form.companyName" placeholder="如 星河科技" autocomplete="organization" />
        </label>
        <label class="field">
          <span>用户名</span>
          <input v-model="form.username" placeholder="3-32 位小写字母、数字或下划线" autocomplete="username" />
        </label>
        <label class="field">
          <span>密码</span>
          <input
            v-model="form.password"
            type="password"
            placeholder="至少 8 位，包含字母与数字"
            autocomplete="current-password"
            @keyup.enter="submit"
          />
        </label>
        <label v-if="isRegister" class="field">
          <span>显示名（可选）</span>
          <input v-model="form.displayName" placeholder="如 星河管理员" autocomplete="nickname" />
        </label>
      </div>

      <button class="btn primary auth-submit" :disabled="loading" @click="submit">
        {{ loading ? '处理中…' : isRegister ? '创建企业并登录' : '登录' }}
      </button>

      <div class="auth-demo">
        <div class="auth-demo-title">演示账号</div>
        <button class="auth-demo-item" @click="fillDemo('admin', 'admin123')">
          <strong>云杉商城</strong>
          <span>admin / admin123</span>
        </button>
        <button class="auth-demo-item" @click="fillDemo('horizon', 'horizon123')">
          <strong>星河科技</strong>
          <span>horizon / horizon123</span>
        </button>
        <p class="hint">注册即创建一家新企业，注册人自动成为该企业管理员。</p>
      </div>
    </div>
  </div>
</template>
