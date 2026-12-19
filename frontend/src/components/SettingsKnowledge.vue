<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../api/client'
import { confirmDialog, toast } from '../stores/app'

const bases = ref([])
const documents = ref([])
const selectedId = ref('')
const searchResults = ref([])
const loading = ref(false)

const kbForm = reactive({ name: '', kind: 'local', description: '', endpoint: '', apiKey: '' })
const docForm = reactive({ title: '', content: '', source: '' })
const searchQuery = ref('')

async function loadBases() {
  try {
    const res = await api.listKnowledgeBases()
    bases.value = res.items || []
    if (!bases.value.length) return
    if (!selectedId.value) selectedId.value = bases.value[0].id
    await loadDocuments(selectedId.value)
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function loadDocuments(id) {
  selectedId.value = id
  try {
    const res = await api.listDocuments(id)
    documents.value = res.items || []
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function createBase() {
  if (!kbForm.name.trim()) {
    toast('请填写知识库名称', 'error')
    return
  }
  try {
    await api.createKnowledgeBase({ ...kbForm, name: kbForm.name.trim() })
    kbForm.name = ''
    kbForm.description = ''
    toast('知识库已创建', 'success')
    await loadBases()
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function removeBase(id) {
  const confirmed = await confirmDialog({
    title: '删除知识库',
    message: '删除知识库会同时删除其下的文档与切片，且无法恢复，确定继续吗？',
    confirmText: '删除知识库'
  })
  if (!confirmed) return
  try {
    await api.deleteKnowledgeBase(id)
    if (selectedId.value === id) selectedId.value = ''
    await loadBases()
    toast('知识库已删除', 'success')
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function addDocument() {
  if (!selectedId.value) {
    toast('请先选择知识库', 'error')
    return
  }
  if (!docForm.title.trim() || !docForm.content.trim()) {
    toast('标题与内容不能为空', 'error')
    return
  }
  loading.value = true
  try {
    await api.createDocument(selectedId.value, { ...docForm })
    docForm.title = ''
    docForm.content = ''
    docForm.source = ''
    toast('文档已入库并完成切片', 'success')
    await loadDocuments(selectedId.value)
  } catch (err) {
    toast(err.message, 'error')
  } finally {
    loading.value = false
  }
}

async function removeDocument(id) {
  try {
    await api.deleteDocument(id)
    await loadDocuments(selectedId.value)
    toast('文档已删除', 'success')
  } catch (err) {
    toast(err.message, 'error')
  }
}

async function search() {
  if (!searchQuery.value.trim()) return
  try {
    const res = await api.searchKnowledge({ query: searchQuery.value, kbIds: [selectedId.value], topK: 5 })
    searchResults.value = res.items || []
  } catch (err) {
    toast(err.message, 'error')
  }
}

onMounted(loadBases)
</script>

<template>
  <div class="section">
    <div class="section-title"><span>知识库列表</span></div>
    <div v-for="kb in bases" :key="kb.id" class="card" :style="{ borderColor: kb.id === selectedId ? '#6384ff' : '' }">
      <div class="list-row" style="border: none; padding: 0">
        <div class="list-main" style="cursor: pointer" @click="loadDocuments(kb.id)">
          <strong>{{ kb.name }}</strong>
          <span>{{ kb.kind === 'external' ? '第三方知识库 · ' + kb.endpoint : '本地知识库' }} · {{ kb.description }}</span>
        </div>
        <div style="display: flex; gap: 6px">
          <button class="btn sm" @click="loadDocuments(kb.id)">查看文档</button>
          <button class="btn sm danger" @click="removeBase(kb.id)">删除</button>
        </div>
      </div>
    </div>
    <div v-if="!bases.length" class="empty-tip">暂无知识库</div>
  </div>

  <div class="section">
    <div class="section-title"><span>新建知识库</span></div>
    <div class="card">
      <div class="form-grid">
        <label class="field">
          <span>名称</span>
          <input v-model="kbForm.name" placeholder="如 售后政策库" />
        </label>
        <label class="field">
          <span>类型</span>
          <select v-model="kbForm.kind">
            <option value="local">本地知识库</option>
            <option value="external">第三方知识库</option>
          </select>
        </label>
        <label v-if="kbForm.kind === 'external'" class="field">
          <span>检索接口</span>
          <input v-model="kbForm.endpoint" placeholder="https://kb.example.com/search" />
        </label>
        <label v-if="kbForm.kind === 'external'" class="field">
          <span>API Key（可选）</span>
          <input v-model="kbForm.apiKey" type="password" />
        </label>
        <label class="field">
          <span>描述</span>
          <input v-model="kbForm.description" />
        </label>
      </div>
      <button class="btn primary" style="margin-top: 10px" @click="createBase">创建知识库</button>
      <div class="hint" style="margin-top: 8px">
        第三方知识库需实现 <code>POST 检索接口</code>，接收 <code>{query, top_k, knowledge_ids}</code>，返回 <code>{items:[{title, content, score}]}</code>。
      </div>
    </div>
  </div>

  <div class="section">
    <div class="section-title">
      <span>文档管理</span>
      <span style="font-weight: 400; text-transform: none">{{ selectedId || '未选择知识库' }}</span>
    </div>
    <div v-for="doc in documents" :key="doc.id" class="list-row">
      <div class="list-main">
        <strong>{{ doc.title }}</strong>
        <span>{{ doc.chunkNum }} 个切片 · {{ doc.source || '手动录入' }}</span>
      </div>
      <button class="btn sm danger" @click="removeDocument(doc.id)">删除</button>
    </div>
    <div v-if="!documents.length" class="empty-tip">该知识库暂无文档</div>
  </div>

  <div class="section">
    <div class="section-title"><span>新增文档</span></div>
    <div class="card">
      <div class="form-grid">
        <label class="field">
          <span>标题</span>
          <input v-model="docForm.title" placeholder="文档标题" />
        </label>
        <label class="field">
          <span>来源说明（可选）</span>
          <input v-model="docForm.source" placeholder="如 官网帮助中心" />
        </label>
      </div>
      <label class="field" style="margin-top: 10px">
        <span>Markdown 内容</span>
        <textarea v-model="docForm.content" rows="6" placeholder="支持 Markdown，会按标题与长度自动切片"></textarea>
      </label>
      <button class="btn primary" style="margin-top: 10px" :disabled="loading" @click="addDocument">
        {{ loading ? '入库中…' : '切片并入库' }}
      </button>
    </div>
  </div>

  <div class="section">
    <div class="section-title"><span>检索测试</span></div>
    <div class="card">
      <div style="display: flex; gap: 8px">
        <input
          v-model="searchQuery"
          style="flex: 1; padding: 8px 10px; border: 1px solid var(--border); border-radius: 9px; outline: none"
          placeholder="输入问题测试当前知识库召回"
          @keydown.enter="search"
        />
        <button class="btn primary" @click="search">检索</button>
      </div>
      <div v-for="item in searchResults" :key="item.chunkId" class="list-row">
        <div class="list-main">
          <strong>{{ item.title }} · {{ (item.score * 100).toFixed(1) }}%</strong>
          <span>{{ item.content.slice(0, 140) }}</span>
        </div>
      </div>
      <div v-if="searchQuery && !searchResults.length" class="empty-tip" style="margin-top: 10px">暂无召回结果</div>
    </div>
  </div>
</template>
