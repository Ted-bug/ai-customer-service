<script setup>
import { nextTick, onMounted, ref, watch } from 'vue'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import hljs from 'highlight.js'

const props = defineProps({
  content: { type: String, default: '' }
})

const container = ref(null)

marked.setOptions({ gfm: true, breaks: true })

function render() {
  const raw = marked.parse(props.content || '')
  return DOMPurify.sanitize(raw, {
    ADD_TAGS: ['video', 'source'],
    ADD_ATTR: ['controls', 'poster', 'playsinline', 'preload']
  })
}

const html = ref(render())

async function enhance() {
  await nextTick()
  const el = container.value
  if (!el) return
  el.querySelectorAll('pre code').forEach((block) => {
    try {
      hljs.highlightElement(block)
    } catch {
      // 忽略高亮失败
    }
  })
  // 图片链接渲染为图片，视频链接渲染为播放器，满足“发送图片/视频链接”的需求。
  el.querySelectorAll('a[href]').forEach((anchor) => {
    const href = anchor.getAttribute('href') || ''
    if (/\.(png|jpe?g|gif|webp)(\?.*)?$/i.test(href)) {
      const img = document.createElement('img')
      img.src = href
      img.alt = anchor.textContent || '图片'
      img.className = 'md-image'
      anchor.replaceWith(img)
    } else if (/\.(mp4|webm|mov)(\?.*)?$/i.test(href)) {
      const video = document.createElement('video')
      video.src = href
      video.controls = true
      video.className = 'md-video'
      video.setAttribute('preload', 'metadata')
      anchor.replaceWith(video)
    } else {
      anchor.setAttribute('target', '_blank')
      anchor.setAttribute('rel', 'noopener noreferrer')
    }
  })
}

onMounted(enhance)
watch(
  () => props.content,
  () => {
    html.value = render()
    enhance()
  }
)
</script>

<template>
  <div ref="container" class="md" v-html="html"></div>
</template>
