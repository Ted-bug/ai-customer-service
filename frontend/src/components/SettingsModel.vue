<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../api/client'
import { confirmDialog, state, toast } from '../stores/app'

const providers = ref([])
const models = ref([])
const loading = ref(false)
const creating = ref(false)

const form = reactive({
  providerName: '',
  kind: 'openai',
  baseUrl: '',
  apiKey: '',
  model: '',
  name: '',
  temperature: 0.3,
  maxTokens: 2048,
  isDefault: false
})

async function load() {
  loading.value = true
  try {
    const res = await api.listModels()
    providers.value = res.providers || []
    models.value = res.models || []
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    loading.value = false
  }
}

async function addModel() {
  if (!form.model.trim()) {
    toast('请填写模型标识（如 gpt-4o-mini / deepseek-chat）', 'error')
    return
  }
  creating.value = true
  try {
    await api.createModel({ ...form, model: form.model.trim(), name: form.name.trim() || form.model.trim() })
    toast('模型已添加', 'success')
    await load()
    form.model = ''
    form.name = ''
    if (form.isDefault) form.isDefault = false
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    creating.value = false
  }
}

async function discover() {
  if (!form.baseUrl.trim()) {
    toast('请填写平台地址，例如 https://api.deepseek.com/v1', 'error')
    return
  }
  creating.value = true
  try {
    const res = await api.discoverModels({
      providerName: form.providerName.trim() || '平台批量接入',
      baseUrl: form.baseUrl.trim(),
      apiKey: form.apiKey.trim()
    })
    toast(`平台模型接入完成，新增 ${res.items.length} 个模型`, 'success')
    await load()
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    creating.value = false
  }
}

async function setDefault(id) {
  try {
    await api.setDefaultModel(id)
    toast('已设为默认模型', 'success')
    await load()
    if (state.currentSession) {
      state.currentSession.modelConfigId = id
    }
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function remove(id) {
  const confirmed = await confirmDialog({
    title: '删除模型配置',
    message: '删除后无法恢复；若模型正被工作区使用，需要先调整工作区配置。',
    confirmText: '删除模型'
  })
  if (!confirmed) return
  try {
    await api.deleteModel(id)
    await load()
  } catch (err) {
    toast(err.message, 'error')
  }
}

onMounted(load)
</script>

<template>
  <div class="section">
    <div class="section-title">
      <span>已接入模型</span>
      <button class="btn sm" :disabled="loading" @click="load">刷新</button>
    </div>
    <div v-if="!models.length" class="empty-tip">暂无模型，请先添加或从平台批量拉取。</div>
    <div v-for="model in models" :key="model.id" class="card">
      <div class="list-row" style="border: none; padding: 0">
        <div class="list-main">
          <strong>
            {{ model.name }}
            <span v-if="model.isDefault" class="chip teal" style="margin-left: 6px">默认</span>
          </strong>
          <span>{{ model.provider }} · {{ model.model }} · {{ model.kind }} · {{ model.baseUrl || '本地模型' }}</span>
        </div>
        <div style="display: flex; gap: 6px">
          <button class="btn sm" :disabled="model.isDefault" @click="setDefault(model.id)">设为默认</button>
          <button class="btn sm danger" @click="remove(model.id)">删除</button>
        </div>
      </div>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>单模型接入</span></div>
    <div class="card">
      <div class="form-grid">
        <label class="field">
          <span>平台名称</span>
          <input v-model="form.providerName" placeholder="如 DeepSeek / 公司网关" />
        </label>
        <label class="field">
          <span>模型标识</span>
          <input v-model="form.model" placeholder="如 deepseek-chat" />
        </label>
        <label class="field">
          <span>Base URL</span>
          <input v-model="form.baseUrl" placeholder="https://api.deepseek.com/v1" />
        </label>
        <label class="field">
          <span>API Key</span>
          <input v-model="form.apiKey" type="password" placeholder="sk-..." />
        </label>
        <label class="field">
          <span>展示名称（可选）</span>
          <input v-model="form.name" placeholder="默认与模型标识一致" />
        </label>
        <label class="field">
          <span>温度</span>
          <input v-model.number="form.temperature" type="number" step="0.1" min="0" max="2" />
        </label>
        <label class="field">
          <span>Max Tokens</span>
          <input v-model.number="form.maxTokens" type="number" min="256" step="128" />
        </label>
        <label class="field inline">
          <span>设为默认模型</span>
          <input v-model="form.isDefault" class="switch" type="checkbox" />
        </label>
      </div>
      <div style="display: flex; gap: 8px; margin-top: 12px">
        <button class="btn primary" :disabled="creating" @click="addModel">添加模型</button>
        <button class="btn" :disabled="creating" @click="discover">从平台批量拉取模型</button>
      </div>
      <div class="hint" style="margin-top: 10px">
        平台批量接入会请求 <code>{{ form.baseUrl || 'Base URL' }}/models</code> 获取模型清单并一次性写入，适合 OpenAI 兼容网关。
      </div>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>已登记平台</span></div>
    <div v-if="!providers.length" class="empty-tip">暂无平台记录</div>
    <div v-for="provider in providers" :key="provider.id" class="list-row">
      <div class="list-main">
        <strong>{{ provider.name }}</strong>
        <span>{{ provider.kind }} · {{ provider.baseUrl || '本地' }}</span>
      </div>
    </div>
  </div>
</template>
