<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../api/client'
import { confirmDialog, promptDialog, state, toast } from '../stores/app'
import { DEFAULT_WORKSPACE } from '../constants'

const workspaces = ref([])
const models = ref([])
const knowledgeBases = ref([])
const capabilities = ref({ tools: [], skills: [], mcp: [], rewriteModes: [], rerankModes: [] })
const selectedId = ref('')
const saving = ref(false)

const form = reactive({ ...DEFAULT_WORKSPACE, knowledgeBaseIds: [], enabledTools: [], enabledSkills: [], enabledMcp: [] })

function applyWorkspace(ws) {
  Object.assign(form, {
    ...DEFAULT_WORKSPACE,
    ...ws,
    knowledgeBaseIds: [...(ws.knowledgeBaseIds || [])],
    enabledTools: [...(ws.enabledTools || [])],
    enabledSkills: [...(ws.enabledSkills || [])],
    enabledMcp: [...(ws.enabledMcp || [])]
  })
}

async function load() {
  try {
    const [wsRes, modelRes, kbRes, capRes] = await Promise.all([
      api.listWorkspaces(),
      api.listModels(),
      api.listKnowledgeBases(),
      api.capabilities()
    ])
    workspaces.value = wsRes.items || []
    models.value = modelRes.models || []
    knowledgeBases.value = kbRes.items || []
    capabilities.value = capRes
    if (!workspaces.value.length) return
    const current = workspaces.value.find((ws) => ws.id === state.currentSession?.workspaceId) || workspaces.value[0]
    selectedId.value = current.id
    applyWorkspace(current)
  } catch (err) {
    toast(err.message, 'error')
  }
}

function selectWorkspace(id) {
  const ws = workspaces.value.find((item) => item.id === id)
  if (!ws) return
  selectedId.value = id
  applyWorkspace(ws)
}

function toggle(listName, value) {
  const list = form[listName]
  const idx = list.indexOf(value)
  if (idx >= 0) list.splice(idx, 1)
  else list.push(value)
}

async function save() {
  saving.value = true
  try {
    // 只提交可编辑字段，form 中的 id、createdAt 等只读字段不属于更新补丁。
    const payload = Object.fromEntries(Object.keys(DEFAULT_WORKSPACE).map((key) => [key, form[key]]))
    const saved = await api.updateWorkspace(selectedId.value, payload)
    const idx = workspaces.value.findIndex((ws) => ws.id === saved.id)
    if (idx >= 0) workspaces.value[idx] = saved
    toast('工作区已保存', 'success')
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    saving.value = false
  }
}

async function createWorkspace() {
  const name = await promptDialog({
    title: '新建工作区',
    message: '为工作区起一个便于区分的名称',
    defaultValue: '客服工作区',
    placeholder: '例如：售后工作区',
    confirmText: '创建'
  })
  if (!name) return
  try {
    const created = await api.createWorkspace({
      ...DEFAULT_WORKSPACE,
      name,
      modelConfigId: models.value.find((m) => m.isDefault)?.id || '',
      knowledgeBaseIds: knowledgeBases.value.map((kb) => kb.id),
      enabledTools: capabilities.value.tools.map((tool) => tool.name),
      enabledSkills: capabilities.value.skills.map((skill) => skill.name),
      enabledMcp: []
    })
    workspaces.value.push(created)
    selectWorkspace(created.id)
    toast('工作区已创建', 'success')
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function removeWorkspace() {
  if (workspaces.value.length <= 1) {
    toast('至少保留一个工作区', 'error')
    return
  }
  const confirmed = await confirmDialog({
    title: '删除工作区',
    message: '删除后无法恢复；若工作区仍被会话引用，需要先调整相关会话。',
    confirmText: '删除工作区'
  })
  if (!confirmed) return
  try {
    await api.deleteWorkspace(selectedId.value)
    workspaces.value = workspaces.value.filter((ws) => ws.id !== selectedId.value)
    selectWorkspace(workspaces.value[0].id)
    toast('工作区已删除', 'success')
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function applyToSession() {
  if (!state.currentSession) return
  try {
    await api.updateSession(state.currentSession.id, { workspaceId: selectedId.value })
    state.currentSession.workspaceId = selectedId.value
    toast('已应用到当前会话', 'success')
  } catch (err) {
    toast(err.message, 'error')
  }
}

onMounted(load)
</script>

<template>
  <div class="section">
    <div class="section-title">
      <span>工作区</span>
      <div style="display: flex; gap: 6px">
        <button class="btn sm" @click="createWorkspace">新建</button>
        <button class="btn sm danger" @click="removeWorkspace">删除</button>
      </div>
    </div>
    <div class="card">
      <div class="form-grid">
        <label class="field">
          <span>选择工作区</span>
          <select :value="selectedId" @change="selectWorkspace($event.target.value)">
            <option v-for="ws in workspaces" :key="ws.id" :value="ws.id">{{ ws.name }}</option>
          </select>
        </label>
        <label class="field">
          <span>绑定模型</span>
          <select v-model="form.modelConfigId">
            <option value="">跟随默认模型</option>
            <option v-for="model in models" :key="model.id" :value="model.id">
              {{ model.name }}{{ model.isDefault ? '（默认）' : '' }}
            </option>
          </select>
        </label>
        <label class="field">
          <span>名称</span>
          <input v-model="form.name" />
        </label>
        <label class="field">
          <span>描述</span>
          <input v-model="form.description" />
        </label>
      </div>
      <label class="field" style="margin-top: 10px">
        <span>系统提示词</span>
        <textarea v-model="form.systemPrompt" placeholder="定义客服角色、语气与业务边界"></textarea>
      </label>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>生成与检索参数</span></div>
    <div class="card">
      <div class="form-grid">
        <label class="field">
          <span>温度 {{ form.temperature }}</span>
          <input v-model.number="form.temperature" type="range" min="0" max="1" step="0.05" />
        </label>
        <label class="field">
          <span>Top P {{ form.topP }}</span>
          <input v-model.number="form.topP" type="range" min="0.1" max="1" step="0.05" />
        </label>
        <label class="field">
          <span>Max Tokens</span>
          <input v-model.number="form.maxTokens" type="number" min="256" step="128" />
        </label>
        <label class="field">
          <span>检索条数 TopK</span>
          <input v-model.number="form.topK" type="number" min="1" max="12" />
        </label>
        <label class="field">
          <span>相关度阈值 {{ form.ragThreshold }}</span>
          <input v-model.number="form.ragThreshold" type="range" min="0.05" max="0.8" step="0.01" />
        </label>
      </div>
      <div class="form-grid" style="margin-top: 10px">
        <label class="field inline">
          <span>启用多轮查询改写</span>
          <input v-model="form.enableRewrite" class="switch" type="checkbox" />
        </label>
        <label class="field">
          <span>改写模式</span>
          <select v-model="form.rewriteMode">
            <option v-for="mode in capabilities.rewriteModes" :key="mode" :value="mode">{{ mode }}</option>
          </select>
        </label>
        <label class="field inline">
          <span>启用检索重排</span>
          <input v-model="form.enableRerank" class="switch" type="checkbox" />
        </label>
        <label class="field">
          <span>重排模式</span>
          <select v-model="form.rerankMode">
            <option v-for="mode in capabilities.rerankModes" :key="mode" :value="mode">{{ mode }}</option>
          </select>
        </label>
      </div>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>知识库范围</span></div>
    <div class="check-grid">
      <label v-for="kb in knowledgeBases" :key="kb.id" class="check-item">
        <input
          type="checkbox"
          :checked="form.knowledgeBaseIds.includes(kb.id)"
          @change="toggle('knowledgeBaseIds', kb.id)"
        />
        <div>
          <strong>{{ kb.name }}</strong>
          <span>{{ kb.kind === 'external' ? '第三方知识库' : '本地知识库' }}</span>
        </div>
      </label>
      <div v-if="!knowledgeBases.length" class="empty-tip">暂无知识库，请先在「知识库」页签创建。</div>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>Tool / Skill / MCP</span></div>
    <div class="check-grid">
      <label v-for="tool in capabilities.tools" :key="tool.name" class="check-item">
        <input
          type="checkbox"
          :checked="form.enabledTools.includes(tool.name)"
          @change="toggle('enabledTools', tool.name)"
        />
        <div>
          <strong>{{ tool.displayName || tool.name }}</strong>
          <span>{{ tool.description }}</span>
        </div>
      </label>
      <label v-for="skill in capabilities.skills" :key="skill.name" class="check-item">
        <input
          type="checkbox"
          :checked="form.enabledSkills.includes(skill.name)"
          @change="toggle('enabledSkills', skill.name)"
        />
        <div>
          <strong>Skill · {{ skill.name }}</strong>
          <span>{{ skill.description }}</span>
        </div>
      </label>
      <label v-for="server in capabilities.mcp" :key="server.name" class="check-item">
        <input
          type="checkbox"
          :checked="form.enabledMcp.includes(server.name)"
          @change="toggle('enabledMcp', server.name)"
        />
        <div>
          <strong>MCP · {{ server.name }}</strong>
          <span>{{ server.description || server.transport }}</span>
        </div>
      </label>
    </div>
    <div v-if="!capabilities.mcp?.length" class="hint" style="margin-top: 8px">
      未配置 MCP 服务。可在 <code>backend/configs/mcp.json</code> 中添加后重启后端。
    </div>
  </div>

  <div style="display: flex; gap: 8px">
    <button class="btn primary" :disabled="saving || !selectedId" @click="save">保存工作区</button>
    <button class="btn" :disabled="!selectedId" @click="applyToSession">应用到当前会话</button>
  </div>
</template>
