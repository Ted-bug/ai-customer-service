<script setup>
import { onMounted } from 'vue'
import SessionSidebar from './components/SessionSidebar.vue'
import ChatPanel from './components/ChatPanel.vue'
import SettingsDrawer from './components/SettingsDrawer.vue'
import ToastStack from './components/ToastStack.vue'
import AppDialog from './components/AppDialog.vue'
import LoginView from './views/LoginView.vue'
import { actions, state, toast } from './stores/app'

onMounted(async () => {
  try {
    await actions.boot()
  } catch (err) {
    toast(err.message || '初始化失败，请检查后端服务', 'error')
  }
})
</script>

<template>
  <div v-if="!state.authReady" class="boot-screen">
    <div class="boot-spinner"></div>
    <span>正在校验登录状态…</span>
  </div>

  <LoginView v-else-if="!state.authUser" />

  <div v-else class="app-shell">
    <SessionSidebar />
    <main class="main-panel">
      <ChatPanel v-if="state.currentSession" :key="state.currentTenantId" />
      <div v-else class="empty-state">
        <div>
          <h2 style="margin-bottom: 8px">正在准备会话…</h2>
          <p>如果长时间没有响应，请检查后端服务是否已启动。</p>
        </div>
      </div>
    </main>
    <SettingsDrawer v-if="state.settingsOpen" :key="state.currentTenantId" />
    <ToastStack />
  </div>
  <AppDialog />
</template>
