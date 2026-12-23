<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Check, Copy, Maximize2, Minimize2, WrapText } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    modelValue: string
    readonly?: boolean
    heightClass?: string
    fullscreen?: boolean
  }>(),
  {
    readonly: false,
    heightClass: 'h-[440px]',
    fullscreen: false,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'update:fullscreen', value: boolean): void
}>()

const textareaRef = ref<HTMLTextAreaElement | null>(null)
const preRef = ref<HTMLPreElement | null>(null)
const gutterRef = ref<HTMLDivElement | null>(null)
const minimapCanvasRef = ref<HTMLCanvasElement | null>(null)
const minimapTrackRef = ref<HTMLDivElement | null>(null)

const copied = ref(false)
const wordWrap = ref(false)
const draggingMinimap = ref(false)
const viewportTopPct = ref(0)
const viewportHeightPct = ref(20)

const lines = computed(() => (props.modelValue || '').split('\n'))
const lineCount = computed(() => Math.max(1, lines.value.length))

function escapeHtml(str: string): string {
  return str
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
}

// Single-pass tokenizer for flow structures like { name: 'foo', port: 443 } or ['a', 'b']
// Avoids regex-on-HTML corruption!
const FLOW_TOKEN_RE = /'(?:\\.|[^'\\])*'|"(?:\\.|[^"\\])*"|[{}\[\],]|([a-zA-Z0-9_@.-]+)(\s*:)|\b(?:true|false|null)\b|-?\d+(?:\.\d+)?/g

function highlightFlow(raw: string): string {
  let out = ''
  let lastIdx = 0
  FLOW_TOKEN_RE.lastIndex = 0
  let m: RegExpExecArray | null
  while ((m = FLOW_TOKEN_RE.exec(raw)) !== null) {
    if (m.index > lastIdx) {
      out += `<span class="text-[#d4d4d4]">${escapeHtml(raw.slice(lastIdx, m.index))}</span>`
    }
    const tok = m[0]
    if (tok.startsWith("'") || tok.startsWith('"')) {
      out += `<span class="text-[#ce9178]">${escapeHtml(tok)}</span>`
    } else if (tok === '{' || tok === '}' || tok === '[' || tok === ']' || tok === ',') {
      out += `<span class="text-[#ffd700]">${escapeHtml(tok)}</span>`
    } else if (m[1] && m[2]) {
      out += `<span class="text-[#9cdcfe]">${escapeHtml(m[1])}</span><span class="text-[#d4d4d4]">${escapeHtml(m[2])}</span>`
    } else if (/^(?:true|false|null)$/.test(tok)) {
      out += `<span class="text-[#569cd6]">${tok}</span>`
    } else {
      out += `<span class="text-[#b5cea8]">${tok}</span>`
    }
    lastIdx = m.index + tok.length
  }
  if (lastIdx < raw.length) {
    out += `<span class="text-[#d4d4d4]">${escapeHtml(raw.slice(lastIdx))}</span>`
  }
  return out
}

function highlightScalar(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return escapeHtml(raw)

  if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
    return highlightFlow(raw)
  }

  if (
    (trimmed.startsWith("'") && trimmed.endsWith("'")) ||
    (trimmed.startsWith('"') && trimmed.endsWith('"'))
  ) {
    return `<span class="text-[#ce9178]">${escapeHtml(raw)}</span>`
  }

  if (/^(true|false|yes|no|null|~)$/i.test(trimmed)) {
    return `<span class="text-[#569cd6]">${escapeHtml(raw)}</span>`
  }

  if (/^-?\d+(\.\d+)?$/.test(trimmed)) {
    return `<span class="text-[#b5cea8]">${escapeHtml(raw)}</span>`
  }

  const commentIdx = raw.indexOf(' #')
  if (commentIdx !== -1) {
    return (
      highlightScalar(raw.slice(0, commentIdx)) +
      `<span class="text-[#6a9955]">${escapeHtml(raw.slice(commentIdx))}</span>`
    )
  }

  return `<span class="text-[#ce9178]">${escapeHtml(raw)}</span>`
}

function highlightLine(line: string): string {
  if (!line) return ' '

  if (/^\s*#/.test(line)) {
    return `<span class="text-[#6a9955]">${escapeHtml(line)}</span>`
  }

  const kvMatch = line.match(/^(\s*(?:-\s+)?)([^:#\n][^:\n]*?)(:)(\s*)(.*)$/)
  if (kvMatch) {
    const [, prefix, key, colon, space, val] = kvMatch
    const styledPrefix = escapeHtml(prefix).replace('-', '<span class="text-[#569cd6]">-</span>')
    const styledKey = `<span class="text-[#9cdcfe]">${escapeHtml(key)}</span>`
    const styledColon = `<span class="text-[#d4d4d4]">${colon}</span>`
    const styledVal = val ? highlightScalar(val) : ''
    return `${styledPrefix}${styledKey}${styledColon}${escapeHtml(space)}${styledVal}`
  }

  const listMatch = line.match(/^(\s*)(-)(\s+)(.*)$/)
  if (listMatch) {
    const [, indent, dash, space, val] = listMatch
    return `${escapeHtml(indent)}<span class="text-[#569cd6]">${dash}</span>${escapeHtml(space)}${highlightScalar(val)}`
  }

  const uriMatch = line.match(/^([a-zA-Z0-9+.-]+:\/\/)(.*)$/)
  if (uriMatch) {
    const [, scheme, rest] = uriMatch
    const hashIdx = rest.indexOf('#')
    if (hashIdx !== -1) {
      return `<span class="text-[#569cd6]">${escapeHtml(scheme)}</span><span class="text-[#d4d4d4]">${escapeHtml(rest.slice(0, hashIdx))}</span><span class="text-[#ce9178]">${escapeHtml(rest.slice(hashIdx))}</span>`
    }
    return `<span class="text-[#569cd6]">${escapeHtml(scheme)}</span><span class="text-[#d4d4d4]">${escapeHtml(rest)}</span>`
  }

  return `<span class="text-[#d4d4d4]">${escapeHtml(line)}</span>`
}

const highlightedHtml = computed(() => {
  return lines.value.map(highlightLine).join('\n') + '\n'
})

function updateViewportIndicator() {
  const ta = textareaRef.value
  if (!ta) return
  const scrollH = Math.max(1, ta.scrollHeight)
  const clientH = Math.max(1, ta.clientHeight)
  const ratio = Math.min(1, clientH / scrollH)
  viewportHeightPct.value = Math.max(6, ratio * 100)
  const maxScroll = Math.max(1, scrollH - clientH)
  const scrollRatio = Math.min(1, Math.max(0, ta.scrollTop / maxScroll))
  viewportTopPct.value = scrollRatio * (100 - viewportHeightPct.value)
}

function drawMinimap() {
  const canvas = minimapCanvasRef.value
  const track = minimapTrackRef.value
  if (!canvas || !track) return

  const width = Math.max(48, track.clientWidth)
  const height = Math.max(100, track.clientHeight)
  const dpr = window.devicePixelRatio || 1
  canvas.width = Math.floor(width * dpr)
  canvas.height = Math.floor(height * dpr)

  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.scale(dpr, dpr)
  ctx.clearRect(0, 0, width, height)

  const arr = lines.value
  const total = Math.max(1, arr.length)
  const rowStep = height / total
  const barH = Math.max(1, Math.min(2.4, rowStep * 0.72))

  for (let i = 0; i < total; i++) {
    const raw = arr[i]
    const trimmed = raw.trim()
    if (!trimmed) continue

    const y = i * rowStep
    const indent = raw.length - raw.trimStart().length
    const x = Math.min(width - 8, 4 + indent * 0.9)
    const barW = Math.min(width - x - 4, Math.max(4, trimmed.length * 0.55))

    if (trimmed.startsWith('#')) {
      ctx.fillStyle = 'rgba(106, 153, 85, 0.55)'
    } else if (/^[a-zA-Z0-9_-]+:\s*$/.test(trimmed)) {
      // Top-level / section YAML keys highlighted brighter for easy navigation
      ctx.fillStyle = 'rgba(156, 220, 254, 0.9)'
    } else if (trimmed.startsWith('- ')) {
      ctx.fillStyle = 'rgba(206, 145, 120, 0.55)'
    } else if (trimmed.includes(':')) {
      ctx.fillStyle = 'rgba(156, 220, 254, 0.52)'
    } else {
      ctx.fillStyle = 'rgba(212, 212, 212, 0.42)'
    }
    ctx.fillRect(x, y, barW, barH)
  }
}

function jumpFromMinimap(clientY: number) {
  const track = minimapTrackRef.value
  const ta = textareaRef.value
  if (!track || !ta) return
  const rect = track.getBoundingClientRect()
  const pct = Math.min(1, Math.max(0, (clientY - rect.top) / Math.max(1, rect.height)))
  const maxScroll = Math.max(0, ta.scrollHeight - ta.clientHeight)
  ta.scrollTop = pct * maxScroll
  syncScroll()
}

function onMinimapMouseDown(e: MouseEvent) {
  draggingMinimap.value = true
  jumpFromMinimap(e.clientY)
}

function onWindowMouseMove(e: MouseEvent) {
  if (!draggingMinimap.value) return
  jumpFromMinimap(e.clientY)
}

function onWindowMouseUp() {
  draggingMinimap.value = false
}

function syncScroll() {
  const ta = textareaRef.value
  if (!ta) return
  if (preRef.value) {
    preRef.value.scrollTop = ta.scrollTop
    preRef.value.scrollLeft = ta.scrollLeft
  }
  if (gutterRef.value) {
    gutterRef.value.scrollTop = ta.scrollTop
  }
  updateViewportIndicator()
}

function handleKeydown(e: KeyboardEvent) {
  if (props.readonly || e.key !== 'Tab') return
  e.preventDefault()
  const ta = textareaRef.value
  if (!ta) return
  const start = ta.selectionStart
  const end = ta.selectionEnd
  const next = props.modelValue.slice(0, start) + '  ' + props.modelValue.slice(end)
  emit('update:modelValue', next)
  requestAnimationFrame(() => {
    ta.selectionStart = ta.selectionEnd = start + 2
  })
}

async function copyAll() {
  try {
    await navigator.clipboard.writeText(props.modelValue || '')
    copied.value = true
    setTimeout(() => {
      copied.value = false
    }, 1500)
  } catch {}
}

watch(
  () => [props.modelValue, props.fullscreen, wordWrap.value],
  async () => {
    await nextTick()
    drawMinimap()
    updateViewportIndicator()
  }
)

onMounted(async () => {
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
  window.addEventListener('resize', drawMinimap)
  await nextTick()
  drawMinimap()
  updateViewportIndicator()
})

onBeforeUnmount(() => {
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
  window.removeEventListener('resize', drawMinimap)
})
</script>

<template>
  <div
    :class="
      cn(
        'flex flex-col overflow-hidden rounded-lg border border-[#30363d] bg-[#1e1e1e] text-[#d4d4d4]',
        fullscreen ? 'h-[calc(92vh-155px)]' : heightClass
      )
    "
  >
    <!-- Code + Minimap area (strictly bounded by parent height; never expands) -->
    <div class="relative flex flex-1 min-h-0 overflow-hidden">
      <!-- Line numbers gutter -->
      <div
        ref="gutterRef"
        aria-hidden="true"
        class="h-full w-12 shrink-0 select-none overflow-hidden border-r border-[#2d2d2d] bg-[#1a1a1a] py-3 pr-2.5 text-right font-mono text-xs leading-6 text-[#6e7681]"
      >
        <div v-for="n in lineCount" :key="n">{{ n }}</div>
      </div>

      <!-- Highlighted backdrop + transparent textarea overlay -->
      <div class="relative h-full flex-1 min-w-0 overflow-hidden">
        <pre
          ref="preRef"
          aria-hidden="true"
          :class="
            cn(
              'pointer-events-none absolute inset-0 m-0 overflow-hidden p-3 font-mono text-xs leading-6',
              wordWrap ? 'whitespace-pre-wrap break-all' : 'whitespace-pre'
            )
          "
          v-html="highlightedHtml"
        />
        <textarea
          ref="textareaRef"
          :value="modelValue"
          :readonly="readonly"
          spellcheck="false"
          autocomplete="off"
          autocapitalize="off"
          @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
          @scroll="syncScroll"
          @keydown="handleKeydown"
          :class="
            cn(
              'relative z-10 h-full w-full resize-none bg-transparent p-3 font-mono text-xs leading-6 text-transparent caret-[#aeafad] selection:bg-[#264f78]/70 focus:outline-none',
              wordWrap ? 'whitespace-pre-wrap break-all overflow-y-auto overflow-x-hidden' : 'whitespace-pre overflow-auto'
            )
          "
        />
      </div>

      <!-- Right-side interactive Minimap -->
      <div
        ref="minimapTrackRef"
        title="点击或拖动快速跳转"
        @mousedown.prevent="onMinimapMouseDown"
        class="relative w-16 shrink-0 select-none border-l border-[#2d2d2d] bg-[#181818] cursor-pointer overflow-hidden"
      >
        <canvas ref="minimapCanvasRef" class="block h-full w-full pointer-events-none" />
        <div
          class="pointer-events-none absolute left-0 right-0 bg-[#797979]/25 border-y border-[#9cdcfe]/30 transition-[top] duration-75"
          :style="{ top: `${viewportTopPct}%`, height: `${viewportHeightPct}%` }"
        />
      </div>
    </div>

    <!-- Bottom toolbar (always pinned at bottom of editor box) -->
    <div class="shrink-0 flex flex-wrap items-center justify-between gap-2 border-t border-[#2d2d2d] bg-[#181818] px-3 py-2 text-xs text-[#8b949e]">
      <div class="flex items-center gap-1.5">
        <button
          type="button"
          title="复制全部内容"
          @click="copyAll"
          class="inline-flex items-center gap-1 rounded-md px-2.5 py-1 hover:bg-[#2a2d2e] hover:text-[#d4d4d4] transition-colors cursor-pointer"
        >
          <Check v-if="copied" class="h-3.5 w-3.5 text-emerald-400" />
          <Copy v-else class="h-3.5 w-3.5" />
          <span>{{ copied ? '已复制' : '复制' }}</span>
        </button>
        <button
          type="button"
          :title="wordWrap ? '关闭自动换行' : '开启自动换行'"
          @click="wordWrap = !wordWrap"
          :class="
            cn(
              'inline-flex items-center gap-1 rounded-md px-2.5 py-1 hover:bg-[#2a2d2e] hover:text-[#d4d4d4] transition-colors cursor-pointer',
              wordWrap && 'bg-[#2a2d2e] text-[#9cdcfe]'
            )
          "
        >
          <WrapText class="h-3.5 w-3.5" />
          <span>换行</span>
        </button>
        <button
          type="button"
          :title="fullscreen ? '退出全屏编辑' : '全屏编辑'"
          @click="emit('update:fullscreen', !fullscreen)"
          :class="
            cn(
              'inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 font-medium transition-colors cursor-pointer',
              fullscreen
                ? 'border-sky-500/50 bg-sky-500/20 text-sky-300 hover:bg-sky-500/30'
                : 'border-[#3b82f6]/50 bg-[#3b82f6]/15 text-[#9cdcfe] hover:bg-[#3b82f6]/25'
            )
          "
        >
          <Minimize2 v-if="fullscreen" class="h-3.5 w-3.5" />
          <Maximize2 v-else class="h-3.5 w-3.5" />
          <span>{{ fullscreen ? '退出全屏' : '全屏编辑' }}</span>
        </button>
      </div>
      <div class="font-mono text-[11px]">
        {{ lineCount }} 行 · {{ (modelValue || '').length }} 字符
      </div>
    </div>
  </div>
</template>
