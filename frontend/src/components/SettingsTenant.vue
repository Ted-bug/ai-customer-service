<script setup>
import { computed, reactive, ref } from 'vue'
import { api } from '../api/client'
import { actions, confirmDialog, state, toast } from '../stores/app'
import { ROLE_META, TENANT_STATUS_META } from '../constants'

const saving = ref(false)
const form = reactive({ name: '', code: '', remark: '' })

const tenant = computed(() => state.currentTenant)
const isOwner = computed(() => state.authUser?.role === 'owner')
const roleMeta = computed(() => ROLE_META[state.authUser?.role] || ROLE_META.member)
const statusMeta = computed(() => TENANT_STATUS_META[tenant.value?.status] || TENANT_STATUS_META.active)

function fillForm() {
  form.name = tenant.value?.name || ''
  form.code = tenant.value?.code || ''
  form.remark = tenant.value?.remark || ''
}
fillForm()

async function save() {
  if (!form.name.trim()) {
    toast('企业名称不能为空', 'error')
    return
  }
  saving.value = true
  try {
    await api.updateTenant(state.currentTenantId, {
      name: form.name.trim(),
      code: form.code.trim(),
      remark: form.remark.trim()
    })
    await actions.refreshTenant()
    fillForm()
    toast('企业信息已更新', 'success')
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    saving.value = false
  }
}

async function logout() {
  const confirmed = await confirmDialog({
    title: '退出登录',
    message: '退出后需要重新登录才能继续使用。',
    confirmText: '退出登录',
    danger: false
  })
  if (!confirmed) return
  state.settingsOpen = false
  await actions.logout()
}
</script>

<template>
  <div class="section">
    <div class="section-title">
      <span>当前企业</span>
      <span class="chip" :class="statusMeta.tone">{{ statusMeta.label }}</span>
    </div>
    <div class="card">
      <div class="list-row" style="border: none; padding: 0">
        <div class="list-main">
          <strong>{{ tenant?.name || '加载中…' }}</strong>
          <span>编码 {{ tenant?.code || '-' }} · {{ tenant?.remark || '未填写备注' }}</span>
          <span v-if="tenant?.stats" style="display: block; margin-top: 4px">
            {{ tenant.stats.sessions }} 会话 / {{ tenant.stats.workspaces }} 工作区 /
            {{ tenant.stats.knowledgeBases }} 知识库 / {{ tenant.stats.models }} 模型
          </span>
        </div>
      </div>
      <div class="hint" style="margin-top: 10px">
        企业由登录身份推导：接口不再接受客户端传入的租户标识，跨企业访问会被拒绝。
      </div>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>当前账号</span></div>
    <div class="card">
      <div class="list-row" style="border: none; padding: 0">
        <div class="list-main">
          <strong>
            {{ state.authUser?.displayName || state.authUser?.username }}
            <span class="chip teal" style="margin-left: 6px">{{ roleMeta.label }}</span>
          </strong>
          <span>用户名 {{ state.authUser?.username }} · 用户 ID {{ state.authUser?.id }}</span>
          <span>所属企业 {{ tenant?.name || '-' }}（{{ state.currentTenantId || '-' }}）</span>
        </div>
        <button class="btn danger sm" @click="logout">退出登录</button>
      </div>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>企业资料</span></div>
    <div class="card">
      <div v-if="!isOwner" class="hint">仅企业管理员可修改企业资料。</div>
      <template v-else>
        <div class="form-grid">
          <label class="field">
            <span>企业名称</span>
            <input v-model="form.name" placeholder="如 云杉商城" />
          </label>
          <label class="field">
            <span>企业编码</span>
            <input v-model="form.code" placeholder="如 YUNSHAN" />
          </label>
          <label class="field" style="grid-column: 1 / -1">
            <span>备注</span>
            <input v-model="form.remark" placeholder="用于说明该企业的业务范围" />
          </label>
        </div>
        <div style="display: flex; gap: 8px; margin-top: 12px">
          <button class="btn primary" :disabled="saving" @click="save">
            {{ saving ? '保存中…' : '保存修改' }}
          </button>
          <button class="btn ghost" :disabled="saving" @click="fillForm">重置</button>
        </div>
      </template>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>演示账号</span></div>
    <div class="card">
      <div class="list-row" style="border: none; padding: 0">
        <div class="list-main">
          <span><strong>云杉商城</strong>：admin / admin123（含历史演示会话与完整知识库）</span>
          <span><strong>星河科技</strong>：horizon / horizon123（用于验证企业间隔离）</span>
          <span>注册新企业后会自动初始化演示模型、默认工作区、知识库与 FAQ。</span>
        </div>
      </div>
    </div>
  </div>
</template>
