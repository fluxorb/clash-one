<script setup lang="ts">
import { useTrafficPage } from '@/lib/useTrafficPage'
import { computed, ref } from 'vue'
import { ChartBar, ChevronLeft, ChevronRight, Search, Table2 } from 'lucide-vue-next'
import { api } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'

const props = defineProps<{ id: string; days: number; guide?: boolean }>()
const period = ref('today')
const order = ref('total')
const search = ref('')
const { data, failed, loading, load } = useTrafficPage(period, order,
  page => api.trafficDetail('user', props.id, period.value, order.value, search.value, page), search)
const total = computed(() => data.value ? data.value.up + data.value.down : 0)
const missing = computed(() => total.value - (data.value?.linked ?? 0))
const viewKey = 'clash-one.traffic-detail-view'
const views = [
  { id: 'chart', label: '图表', icon: ChartBar },
  { id: 'table', label: '表格', icon: Table2 },
] as const
type View = typeof views[number]['id']
const view = ref<View>('chart')
try {
  if (localStorage.getItem(viewKey) === 'table') view.value = 'table'
} catch { /* 浏览器禁用存储时使用默认视图 */ }

function selectView(mode: View) {
  view.value = mode
  try { localStorage.setItem(viewKey, mode) } catch { /* 仅在当前弹窗内生效 */ }
}

function share(bytes: number) {
  return total.value > 0 ? Math.min(100, Math.max(0, bytes / total.value * 100)) : 0
}
</script>

<template>
  <div class="space-y-4 text-sm">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h3 class="font-semibold">访问域名与目标 IP</h3>
      <div role="group" aria-label="流量显示方式" class="flex rounded-lg bg-muted p-1">
        <button v-for="mode in views" :key="mode.id" type="button" :aria-pressed="view === mode.id"
          class="flex items-center gap-1 rounded-md px-2 py-1.5 text-xs font-medium"
          :class="view === mode.id ? 'bg-background text-foreground shadow-sm' : 'text-muted-foreground hover:text-foreground'"
          @click="selectView(mode.id)">
          <component :is="mode.icon" class="size-3.5" aria-hidden="true" />{{ mode.label }}
        </button>
      </div>
    </div>
    <div class="grid grid-cols-3 gap-2 rounded-xl bg-muted/60 p-3 tabular-nums">
      <div v-for="item in [{ label: '总流量', value: total }, { label: '下载', value: data?.down }, { label: '上传', value: data?.up }]"
        :key="item.label" class="space-y-1">
        <p class="text-xs text-muted-foreground">{{ item.label }}</p>
        <p class="font-semibold sm:text-lg">{{ data ? formatBytes(item.value ?? 0) : '—' }}</p>
      </div>
    </div>
    <div class="flex flex-wrap gap-2">
      <label class="relative min-w-0 flex-1 max-sm:basis-full">
        <Search class="absolute left-3 top-3 size-3.5 text-muted-foreground" />
        <input v-model="search" type="search" placeholder="搜索域名或目标 IP"
          class="h-9 w-full rounded-lg border border-input bg-background pl-9 pr-2 text-xs" />
      </label>
      <select v-model="period" aria-label="明细时间范围" class="h-9 rounded-lg border border-input bg-background px-2 text-xs max-sm:flex-1">
        <option value="today">今天</option>
        <option v-if="days > 1" value="yesterday">昨天</option>
        <option v-if="days >= 7" value="week">近 7 天</option>
        <option v-if="days === 3 || days === 30" value="retained">近 {{ days }} 天</option>
      </select>
      <select v-model="order" aria-label="明细排序" class="h-9 rounded-lg border border-input bg-background px-2 text-xs max-sm:flex-1">
        <option value="total">总流量优先</option>
        <option value="down">下载量优先</option>
        <option value="up">上传量优先</option>
      </select>
    </div>
    <div v-if="failed" class="text-center"><Button variant="outline" @click="load()">读取失败，点击重试</Button></div>
    <div v-else-if="!data?.count" class="py-6 text-center text-muted-foreground">
      {{ loading ? '正在读取…' : search ? '没有匹配的记录' : guide && period === 'today' && !total ? '该用户产生代理流量后，统计数据将在这里显示。' : '该时段暂无关联明细' }}
    </div>
    <div v-else class="divide-y divide-border tabular-nums">
      <div v-for="row in data.rows" :key="row.name" class="space-y-1.5 py-2.5">
        <div class="flex items-baseline gap-2">
          <span class="min-w-0 flex-1 break-all font-medium">{{ row.name }}</span>
          <span class="shrink-0 font-semibold">{{ formatBytes(row.up + row.down) }}</span>
        </div>
        <div class="flex items-center gap-3 text-xs text-muted-foreground">
          <span><b class="text-emerald-500">↓</b> {{ formatBytes(row.down) }}</span>
          <span><b class="text-blue-500">↑</b> {{ formatBytes(row.up) }}</span>
          <span class="ml-auto">{{ share(row.up + row.down).toFixed(1) }}%</span>
        </div>
        <div v-if="view === 'chart'" aria-hidden="true" class="flex h-1.5 overflow-hidden rounded-full bg-muted">
          <div class="bg-emerald-500" :style="{ width: share(row.down) + '%' }" />
          <div class="bg-blue-500" :style="{ width: share(row.up) + '%' }" />
        </div>
      </div>
    </div>
    <p v-if="missing > 0" class="text-xs text-muted-foreground">未关联流量 {{ formatBytes(missing) }}（缺少目标地址或达到明细上限）</p>
    <div v-if="data && data.pages > 1" class="flex items-center gap-2 text-xs">
      <span class="mr-auto">共 {{ data.count }} 项</span>
      <Button size="icon" variant="outline" aria-label="明细上一页" :disabled="loading || data.page <= 1" @click="load(data.page - 1)"><ChevronLeft class="size-4" /></Button>
      <span>{{ data.page }} / {{ data.pages }}</span>
      <Button size="icon" variant="outline" aria-label="明细下一页" :disabled="loading || data.page >= data.pages" @click="load(data.page + 1)"><ChevronRight class="size-4" /></Button>
    </div>
  </div>
</template>
