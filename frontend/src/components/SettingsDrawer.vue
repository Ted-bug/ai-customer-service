<script setup>
import { ref, watch } from 'vue'
import SettingsModel from './SettingsModel.vue'
import SettingsWorkspace from './SettingsWorkspace.vue'
import SettingsKnowledge from './SettingsKnowledge.vue'
import SettingsEvents from './SettingsEvents.vue'
import SettingsTenant from './SettingsTenant.vue'
import { state } from '../stores/app'

const tabs = [
  { key: 'tenant', label: '企业信息' },
  { key: 'model', label: '模型接入' },
  { key: 'workspace', label: '工作区' },
  { key: 'knowledge', label: '知识库' },
  { key: 'events', label: '事件日志' }
]

const active = ref(state.settingsTab || 'tenant')

// 外部（如侧边栏「企业管理」按钮）切换页签时同步。
watch(
  () => state.settingsTab,
  (tab) => {
    if (tab) active.value = tab
  }
)

function close() {
  state.settingsOpen = false
}
</script>

<template>
  <div class="drawer-mask" @click.self="close">
    <div class="drawer">
      <div class="drawer-header">
        <div class="drawer-title">
          <h2>自测配置台</h2>
          <span>企业信息 · 模型接入 · 工作区 · 知识库 · 事件记录</span>
        </div>
        <button class="btn ghost sm" @click="close">✕ 关闭</button>
      </div>
      <div class="drawer-tabs">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          class="drawer-tab"
          :class="{ active: active === tab.key }"
          @click="active = tab.key"
        >
          {{ tab.label }}
        </button>
      </div>
      <div class="drawer-body">
        <SettingsTenant v-if="active === 'tenant'" />
        <SettingsModel v-else-if="active === 'model'" />
        <SettingsWorkspace v-else-if="active === 'workspace'" />
        <SettingsKnowledge v-else-if="active === 'knowledge'" />
        <SettingsEvents v-else />
      </div>
    </div>
  </div>
</template>
