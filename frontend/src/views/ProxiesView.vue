<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { toast } from '@/lib/toast'
import { ArrowDownNarrowWide, Check, ChevronDown, ChevronRight, EyeOff, Gauge, RefreshCw, Search, Wifi } from 'lucide-vue-next'
import SearchField from '@/components/ui/SearchField.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { isDirect } from '@/lib/monitor'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

const props = defineProps<{ currentMode?: string }>()
const emit = defineEmits<{ (e: 'mode-changed', mode: string): void }>()

const proxiesMap = ref<Record<string, any>>({})
const loading = ref(false)
const search = ref('')
const sortDelay = ref(localStorage.getItem('mv_sort_delay') === '1')
const hideTimeout = ref(localStorage.getItem('mv_hide_timeout') === '1')
watch(sortDelay, on => localStorage.setItem('mv_sort_delay', on ? '1' : '0'))
watch(hideTimeout, on => localStorage.setItem('mv_hide_timeout', on ? '1' : '0'))
const mode = ref(props.currentMode || 'rule')
const collapsed = reactive<Record<string, boolean>>({})
const testingGroup = reactive<Record<string, boolean>>({})
const testingNode = reactive<Record<string, boolean>>({})
const pulseKey = ref('')
let pulseTimer: ReturnType<typeof setTimeout> | null = null

const modeOptions = [
  { value: 'rule', label: '规则模式' },
  { value: 'global', label: '全局模式' },
  { value: 'direct', label: '直连模式' },
]

const groups = computed(() => {
  const map = proxiesMap.value
  const globalOrder: string[] = Array.isArray(map.GLOBAL?.all) ? map.GLOBAL.all : []
  const orderIndex = new Map<string, number>()
  globalOrder.forEach((name, idx) => orderIndex.set(name, idx))
  const list: any[] = []
  for (const [name, item] of Object.entries(map)) {
    if (!item || !Array.isArray(item.all)) continue
    if (name === 'GLOBAL' && mode.value !== 'global') continue
    list.push({ ...item, name })
  }
  list.sort((a, b) => {
    if (a.name === 'GLOBAL') return -1
    if (b.name === 'GLOBAL') return 1
    const ia = orderIndex.has(a.name) ? orderIndex.get(a.name)! : Number.MAX_SAFE_INTEGER
    const ib = orderIndex.has(b.name) ? orderIndex.get(b.name)! : Number.MAX_SAFE_INTEGER
    return ia - ib
  })
  return list
})

async function loadProxies() {
  loading.value = true
  try {
    const res = await api.getProxies()
    proxiesMap.value = res.proxies || {}
  } catch (e: any) {
    toast.error('获取节点列表失败', { description: '请确认 mihomo 内核已运行：' + e.message })
  } finally {
    loading.value = false
  }
}

async function switchMode(newMode: string) {
  try {
    await api.patchMihomoConfig({ mode: newMode })
    mode.value = newMode
    emit('mode-changed', newMode)
    toast.success(`已切换为${modeOptions.find((m) => m.value === newMode)?.label}`)
  } catch (e: any) {
    toast.error('切换代理模式失败', { description: e.message })
  }
}

async function selectNode(groupName: string, nodeName: string) {
  try {
    await api.selectProxy(groupName, nodeName)
    if (proxiesMap.value[groupName]) {
      proxiesMap.value[groupName].now = nodeName
    }
    const key = `${groupName}::${nodeName}`
    pulseKey.value = key
    if (pulseTimer) clearTimeout(pulseTimer)
    pulseTimer = setTimeout(() => {
      if (pulseKey.value === key) pulseKey.value = ''
    }, 450)
  } catch (e: any) {
    toast.error('切换节点失败', { description: e.message })
  }
}

let disposed = false
onUnmounted(() => { disposed = true })

const directUrl = 'https://www.baidu.com/'
const proxyUrl = 'https://www.gstatic.com/generate_204'
function target(name: string) {
  return isDirect(name, proxiesMap.value) ? directUrl : proxyUrl
}

async function measure(name: string) {
  const item = proxiesMap.value[name]
  const url = target(name)
  let delay: number
  try {
    delay = (await api.testProxyDelay(name, url)).delay
  } catch (error) {
    if (!(error instanceof Error && /timeout|timed out|deadline exceeded|超时/i.test(error.message))) throw error
    delay = 0
  }
  if (item) {
    item.extra ??= {}
    item.extra[url] = { history: [{ delay }] }
    item.history = [{ delay }]
  }
  return delay
}

async function testGroup(groupName: string) {
  testingGroup[groupName] = true
  try {
    const names: string[] = proxiesMap.value[groupName]?.all || []
    const targets = new Set(names.map(target))
    let okCount = 0
    let failures = 0
    if (targets.size === 1) {
      const res = await api.testGroupDelay(groupName, target(names[0]))
      await loadProxies()
      okCount = Object.values(res || {}).filter(d => d > 0).length
    } else {
      // 混合分组不能共用一个探测地址，限制并发以免压满控制接口。
      let cursor = 0
      async function worker() {
        while (!disposed && cursor < names.length) {
          const name = names[cursor++]
          if (proxiesMap.value[name]?.type === 'Reject') continue
          try {
            if (await measure(name) > 0) okCount++
          } catch { failures++ }
        }
      }
      await Promise.all(Array.from({ length: Math.min(names.length, 8) }, worker))
    }
    if (disposed) return
    if (failures) toast.error(`测速完成，${okCount} 个可用，${failures} 个请求失败`)
    else toast.success(`分组「${groupName}」测速完成（${okCount} 个节点可用）`)
  } catch (e: any) {
    toast.error(`分组「${groupName}」测速失败`, { description: e.message })
  } finally {
    testingGroup[groupName] = false
  }
}

async function testSingle(nodeName: string) {
  testingNode[nodeName] = true
  try {
    await measure(nodeName)
  } catch {
    toast.error('节点测速失败，请重试')
  } finally {
    testingNode[nodeName] = false
  }
}

function getDelay(nodeName: string): number | null {
  const item = proxiesMap.value[nodeName]
  const url = target(nodeName)
  const history = item?.extra?.[url]?.history ?? (url === proxyUrl && !item?.extra?.[directUrl] ? item?.history : null)
  return history?.at(-1)?.delay ?? null
}

function delayClass(delay: number | null) {
  if (delay === null) return 'text-muted-foreground'
  if (delay === 0) return 'text-destructive'
  if (delay < 180) return 'text-emerald-600 dark:text-emerald-400'
  if (delay < 450) return 'text-amber-600 dark:text-amber-400'
  return 'text-destructive'
}

function delayRank(name: string) {
  const delay = getDelay(name)
  if (delay === null) return Number.MAX_SAFE_INTEGER
  return delay === 0 ? Infinity : delay
}

const visibleGroups = computed(() => {
  const query = search.value.trim().toLowerCase()
  return groups.value.map(group => {
    const nodes = group.all.filter((name: string) =>
      (!query || name.toLowerCase().includes(query)) &&
      (!hideTimeout.value || name === group.now || getDelay(name) !== 0)
    )
    // Sort the filtered copy only. Ties keep the original subscription order.
    if (sortDelay.value) nodes.sort((a: string, b: string) => delayRank(a) - delayRank(b))
    return { ...group, nodes }
  }).filter(group => group.nodes.length || (!query && !hideTimeout.value))
})

onMounted(loadProxies)
</script>

<template>
  <div class="space-y-5">
    <!-- Top bar -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">代理节点</h1>
        <p class="hidden md:block text-sm text-muted-foreground mt-0.5">选择出口节点、切换分流模式或进行实时延迟测试</p>
      </div>

      <div class="flex flex-wrap items-center gap-2 md:ml-auto max-md:grid max-md:w-full max-md:grid-cols-[minmax(0,1fr)_auto_auto]">
        <!-- Mode Switcher -->
        <div class="inline-flex max-md:col-span-2 rounded-lg border border-border bg-muted/60 p-1">
          <button
            v-for="opt in modeOptions"
            :key="opt.value"
            type="button"
            @click="switchMode(opt.value)"
            :class="
              cn(
                'rounded-md max-md:flex-1 max-md:min-h-8 max-md:px-1 px-3 py-1 text-xs font-medium transition-all cursor-pointer',
                mode === opt.value
                  ? 'bg-background text-foreground shadow-xs'
                  : 'text-muted-foreground hover:text-foreground'
              )
            "
          >
            {{ opt.label }}
          </button>
        </div>

        <!-- Search -->
        <SearchField v-model="search" class="min-w-0" placeholder="搜索节点..." />

        <Button variant="outline" size="sm" title="按延迟排序" aria-label="按延迟排序" :aria-pressed="sortDelay"
          class="max-md:h-10 max-md:px-2 md:max-2xl:size-8 md:max-2xl:p-0 aria-pressed:border-primary/40 aria-pressed:bg-primary/10 aria-pressed:text-primary dark:aria-pressed:text-blue-400"
          @click="sortDelay = !sortDelay">
          <ArrowDownNarrowWide class="size-4" /><span class="max-[22.5rem]:hidden md:max-2xl:hidden">延迟排序</span>
        </Button>
        <Button variant="outline" size="sm" title="隐藏超时" aria-label="隐藏超时" :aria-pressed="hideTimeout"
          class="max-md:h-10 max-md:px-2 md:max-2xl:size-8 md:max-2xl:p-0 aria-pressed:border-primary/40 aria-pressed:bg-primary/10 aria-pressed:text-primary dark:aria-pressed:text-blue-400"
          @click="hideTimeout = !hideTimeout">
          <EyeOff class="size-4" /><span class="max-[22.5rem]:hidden md:max-2xl:hidden">隐藏超时</span>
        </Button>
        <Button variant="outline" size="sm" class="max-md:col-start-3 max-md:row-start-1 max-md:h-10" :disabled="loading" @click="loadProxies">
          <RefreshCw :class="cn('h-3.5 w-3.5', loading && 'animate-spin')" />
          刷新
        </Button>
      </div>
    </div>

    <Card v-if="!loading && groups.length === 0" class="p-10 text-center text-muted-foreground">
      <Wifi class="mx-auto h-8 w-8 mb-3 opacity-50" />
      <div class="font-medium text-foreground">暂无可用代理组</div>
      <div class="text-xs mt-1">请先在「配置管理」中添加节点或订阅，并确保 mihomo 内核已启动。</div>
    </Card>

    <Card v-else-if="visibleGroups.length === 0" class="p-10 text-center text-muted-foreground">
      <Search class="mx-auto h-7 w-7 mb-2.5 opacity-50" />
      <div class="text-sm font-medium text-foreground">没有匹配的节点</div>
    </Card>

    <!-- Proxy Groups -->
    <div v-else class="space-y-4">
      <Card v-for="g in visibleGroups" :key="g.name" class="overflow-hidden">
        <!-- Group Header -->
        <div
          @click="collapsed[g.name] = !collapsed[g.name]"
          class="flex items-center justify-between gap-3 px-4 py-3 cursor-pointer hover:bg-muted/40 transition-colors"
        >
          <div class="flex items-center gap-2.5 min-w-0 max-md:grid max-md:grid-cols-[auto_minmax(0,1fr)] max-md:gap-y-1">
            <component :is="collapsed[g.name] ? ChevronRight : ChevronDown" class="h-4 w-4 text-muted-foreground shrink-0" />
            <span class="font-semibold text-sm truncate">{{ g.name }}</span>
            <Badge variant="secondary" class="hidden md:inline-flex shrink-0">{{ g.type }}</Badge>
            <span class="max-md:col-start-2 text-xs text-muted-foreground truncate">当前：{{ g.now || '-' }}</span>
            <span
              v-if="g.now && getDelay(g.now) !== null"
              :class="cn('hidden md:inline shrink-0 font-mono text-[11px] font-medium tabular-nums', delayClass(getDelay(g.now)))"
            >
              {{ getDelay(g.now) === 0 ? '超时' : getDelay(g.now) + ' ms' }}
            </span>
          </div>
          <div class="flex items-center gap-2 shrink-0" @click.stop>
            <span class="text-xs text-muted-foreground tabular-nums">
              {{ search.trim() || hideTimeout ? `${g.nodes.length} / ${g.all.length}` : `${g.all.length} 项` }}
            </span>
            <Button variant="outline" size="sm" class="max-md:h-10" :disabled="testingGroup[g.name]" @click="testGroup(g.name)">
              <Gauge :class="cn('h-3.5 w-3.5', testingGroup[g.name] && 'animate-spin')" />
              测速
            </Button>
          </div>
        </div>

        <!-- Nodes Grid -->
        <div
          v-if="!collapsed[g.name]"
          class="grid grid-cols-1 min-[22.5rem]:grid-cols-2 gap-2.5 border-t border-border bg-muted/20 p-2.5 md:p-3.5 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5"
        >
          <div
            v-for="nodeName in g.nodes"
            :key="nodeName"
            @click="selectNode(g.name, nodeName)"
            :class="
              cn(
                'relative flex min-w-0 flex-col justify-between rounded-lg border p-2.5 md:p-3 transition-all duration-150 cursor-pointer select-none active:scale-[0.97]',
                g.now === nodeName
                  ? 'border-primary bg-primary/10 shadow-xs ring-1 ring-primary/30'
                  : 'border-border bg-card hover:border-primary/40 hover:bg-accent/30',
                pulseKey === `${g.name}::${nodeName}` && 'ring-2 ring-primary/60 bg-primary/15 scale-[1.01]'
              )
            "
          >
            <div class="flex items-start justify-between gap-2">
              <div class="text-sm font-medium leading-snug line-clamp-2 [overflow-wrap:anywhere]" :title="nodeName">
                {{ nodeName }}
              </div>
              <span
                v-if="g.now === nodeName"
                class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-action text-primary-foreground"
              >
                <Check class="h-2.5 w-2.5 stroke-[3]" />
              </span>
            </div>
            <div class="mt-1 md:mt-2.5 flex items-center justify-between text-[11px] dark:text-xs">
              <span class="truncate uppercase text-muted-foreground font-mono">
                {{ proxiesMap[nodeName]?.type || 'Node' }}
              </span>
              <button
                type="button"
                @click.stop="testSingle(nodeName)"
                :title="'测速目标 ' + target(nodeName)"
                :class="cn('md:-mr-1.5 shrink-0 max-md:min-h-9 max-md:min-w-12 rounded px-1.5 py-0.5 font-mono font-medium tabular-nums transition-colors hover:bg-muted cursor-pointer', delayClass(getDelay(nodeName)))"
              >
                <span v-if="testingNode[nodeName]">测速中...</span>
                <span v-else-if="getDelay(nodeName) === null">测速</span>
                <span v-else-if="getDelay(nodeName) === 0">超时</span>
                <span v-else>{{ getDelay(nodeName) }} ms</span>
              </button>
            </div>
          </div>
        </div>
      </Card>
    </div>
  </div>
</template>
