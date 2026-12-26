<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import { ChevronDown, Pause, Play, Trash2 } from 'lucide-vue-next'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { wsUrl } from '@/lib/api'

interface LogEntry {
  time: string
  type: string
  payload: string
}

const logs = ref<LogEntry[]>([])
const level = ref('info')
const paused = ref(false)
let ws: WebSocket | null = null

function connect() {
  ws?.close()
  ws = new WebSocket(wsUrl(`/api/mihomo/logs?level=${level.value}`))
  ws.onmessage = (ev) => {
    if (paused.value) return
    try {
      const d = JSON.parse(ev.data)
      logs.value.unshift({
        time: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
        type: d.type || 'info',
        payload: d.payload || '',
      })
      if (logs.value.length > 300) logs.value.pop()
    } catch {}
  }
}

function levelVariant(t: string) {
  if (t === 'error') return 'destructive'
  if (t === 'warning') return 'warning'
  if (t === 'debug') return 'secondary'
  return 'default'
}

watch(level, connect)
onMounted(connect)
onUnmounted(() => ws?.close())
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">内核实时日志</h1>
        <p class="text-sm text-muted-foreground mt-0.5">实时查看 mihomo 路由命中、DNS 解析与异常信息</p>
      </div>
      <div class="flex items-center gap-2">
        <div class="relative">
          <select
            v-model="level"
            class="appearance-none rounded-lg border border-input bg-background py-[7px] pl-2.5 pr-7 text-xs leading-4 focus:outline-none focus:ring-2 focus:ring-ring"
          >
            <option value="debug">Debug</option>
            <option value="info">Info</option>
            <option value="warning">Warning</option>
            <option value="error">Error</option>
          </select>
          <ChevronDown class="pointer-events-none absolute right-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
        </div>
        <Button variant="outline" size="sm" @click="paused = !paused">
          <Play v-if="paused" class="h-3.5 w-3.5" />
          <Pause v-else class="h-3.5 w-3.5" />
          {{ paused ? '继续' : '暂停' }}
        </Button>
        <Button variant="outline" size="sm" @click="logs = []">
          <Trash2 class="h-3.5 w-3.5" />
          清空
        </Button>
      </div>
    </div>

    <Card class="p-3 font-mono text-xs space-y-1.5 max-h-[70vh] overflow-y-auto bg-muted/20">
      <div v-if="logs.length === 0" class="py-12 text-center text-muted-foreground">等待内核日志输出...</div>
      <div v-for="(l, idx) in logs" :key="idx" class="flex items-start gap-2.5 leading-relaxed">
        <span class="text-muted-foreground shrink-0">{{ l.time }}</span>
        <Badge :variant="levelVariant(l.type)" class="shrink-0 uppercase text-[10px]">{{ l.type }}</Badge>
        <span class="break-all">{{ l.payload }}</span>
      </div>
    </Card>
  </div>
</template>
