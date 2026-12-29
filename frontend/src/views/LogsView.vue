<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { ArrowDownUp, Pause, Play, Trash2 } from 'lucide-vue-next'
import SearchField from '@/components/ui/SearchField.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import LevelSelect from '@/components/LevelSelect.vue'
import { logs, clearLogs, startLogs, logStatus } from '@/lib/live'
import type { LogLine } from '@/lib/monitor'

const level = ref('all')
const routesOnly = ref(false)
const paused = shallowRef<LogLine[] | null>(null)
const search = ref('')
const newest = ref(true)
const clock = new Intl.DateTimeFormat('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
const filteredLogs = computed(() => {
  const q = search.value.trim().toLowerCase()
  const rows = (paused.value ?? logs.value).filter(l =>
    (!routesOnly.value || l.route) && (level.value === 'all' || level.value === l.type) &&
    (!q || l.payload.toLowerCase().includes(q) || l.type.includes(q)))
  return newest.value ? rows : rows.reverse()
})

function clear() {
  if (paused.value) paused.value = []
  clearLogs()
}

onMounted(startLogs)
function levelVariant(t: string) {
  if (t === 'error') return 'destructive'
  if (t === 'warn') return 'warning'
  if (t === 'debug') return 'secondary'
  return 'default'
}

</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">实时日志</h1>
        <p class="text-sm text-muted-foreground mt-0.5">{{ paused ? "已暂停显示" : logStatus }} · 匹配 {{ filteredLogs.length }} 条 · 保留最近 1,000 条</p>
      </div>
      <div class="flex items-center gap-2 max-md:w-full flex-wrap">
        <SearchField v-model="search" class="max-md:min-w-0 max-md:flex-1 max-md:basis-full" placeholder="过滤日志关键词..." />
        <LevelSelect v-model="level" />
        <Button size="sm" :variant="routesOnly ? 'default' : 'outline'" :aria-pressed="routesOnly" @click="routesOnly = !routesOnly">仅 TCP / UDP</Button>
        <Button size="sm" variant="outline" @click="newest = !newest"><ArrowDownUp class="size-3.5" />{{ newest ? '最新在前' : '最早在前' }}</Button>
        <Button variant="outline" size="sm" @click="paused = paused ? null : logs">
          <Play v-if="paused" class="h-3.5 w-3.5" />
          <Pause v-else class="h-3.5 w-3.5" />
          {{ paused ? '继续' : '暂停' }}
        </Button>
        <Button variant="outline" size="sm" :disabled="logs.length === 0" @click="clear">
          <Trash2 class="h-3.5 w-3.5" />
          清空
        </Button>
      </div>
    </div>

    <Card class="p-2.5 font-mono text-xs space-y-0.5 max-h-[70vh] overflow-y-auto bg-muted/20">
      <div v-if="filteredLogs.length === 0" class="py-12 text-center text-muted-foreground">
        {{ (paused ?? logs).length === 0 ? '等待日志，只有经过 Mihomo 的流量才会产生路由记录' : '没有匹配的日志记录' }}
      </div>
      <div
        v-for="l in filteredLogs"
        :key="l.id"
        class="flex max-md:flex-wrap items-start gap-2.5 rounded px-2 py-1 leading-relaxed transition-colors hover:bg-muted/50"
      >
        <span class="text-muted-foreground shrink-0 tabular-nums">{{ clock.format(l.at) }}</span>
        <Badge :variant="levelVariant(l.type)" class="shrink-0 uppercase text-[10px]">{{ l.type }}</Badge>
        <span class="max-md:w-full break-all">{{ l.payload }}</span>
      </div>
    </Card>
  </div>
</template>
