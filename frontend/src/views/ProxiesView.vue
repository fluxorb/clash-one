<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { toast } from '@/lib/toast'
import { Check, ChevronDown, ChevronRight, Gauge, RefreshCw, Search, Wifi } from 'lucide-vue-next'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

const props = defineProps<{ currentMode?: string }>()
const emit = defineEmits<{ (e: 'mode-changed', mode: string): void }>()

const proxiesMap = ref<Record<string, any>>({})
const loading = ref(false)
const search = ref('')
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

async function testGroup(groupName: string) {
  testingGroup[groupName] = true
  try {
    const res = await api.testGroupDelay(groupName)
    await loadProxies()
    const okCount = Object.values(res || {}).filter((d) => d > 0).length
    toast.success(`分组「${groupName}」测速完成（${okCount} 个节点可用）`)
  } catch (e: any) {
    toast.error(`分组「${groupName}」测速失败`, { description: e.message })
  } finally {
    testingGroup[groupName] = false
  }
}

async function testSingle(nodeName: string) {
  testingNode[nodeName] = true
  try {
    const res = await api.testProxyDelay(nodeName)
    if (proxiesMap.value[nodeName]) {
      proxiesMap.value[nodeName].history = [{ delay: res.delay }]
    }
  } catch {
    if (proxiesMap.value[nodeName]) {
      proxiesMap.value[nodeName].history = [{ delay: 0 }]
    }
  } finally {
    testingNode[nodeName] = false
  }
}

function getDelay(nodeName: string): number | null {
  const item = proxiesMap.value[nodeName]
  if (!item?.history?.length) return null
  return item.history[item.history.length - 1].delay ?? null
}

function delayClass(delay: number | null) {
  if (delay === null) return 'text-muted-foreground'
  if (delay === 0) return 'text-destructive'
  if (delay < 180) return 'text-emerald-600 dark:text-emerald-400'
  if (delay < 450) return 'text-amber-600 dark:text-amber-400'
  return 'text-destructive'
}

function filteredNodes(all: string[]) {
  const q = search.value.trim().toLowerCase()
  if (!q) return all
  return all.filter((n) => n.toLowerCase().includes(q))
}

onMounted(loadProxies)
</script>

<template>
  <div class="space-y-5">
    <!-- Top bar -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">代理节点</h1>
        <p class="text-sm text-muted-foreground mt-0.5">选择出口节点、切换分流模式或进行实时延迟测试</p>
      </div>

      <div class="flex flex-wrap items-center gap-2">
        <!-- Mode Switcher -->
        <div class="inline-flex rounded-lg border border-border bg-muted/60 p-1">
          <button
            v-for="opt in modeOptions"
            :key="opt.value"
            type="button"
            @click="switchMode(opt.value)"
            :class="
              cn(
                'rounded-md px-3 py-1 text-xs font-medium transition-all cursor-pointer',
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
        <div class="relative">
          <Search class="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-muted-foreground" />
          <input
            v-model="search"
            type="text"
            placeholder="搜索节点..."
            class="h-8 w-44 rounded-lg border border-input bg-background pl-8 pr-3 text-xs focus:outline-none focus:ring-2 focus:ring-ring"
          />
        </div>

        <Button variant="outline" size="sm" :disabled="loading" @click="loadProxies">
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

    <!-- Proxy Groups -->
    <div v-else class="space-y-4">
      <Card v-for="g in groups" :key="g.name" class="overflow-hidden">
        <!-- Group Header -->
        <div
          @click="collapsed[g.name] = !collapsed[g.name]"
          class="flex items-center justify-between gap-3 px-4 py-3 cursor-pointer hover:bg-muted/40 transition-colors"
        >
          <div class="flex items-center gap-2.5 min-w-0">
            <component :is="collapsed[g.name] ? ChevronRight : ChevronDown" class="h-4 w-4 text-muted-foreground shrink-0" />
            <span class="font-semibold text-sm">{{ g.name }}</span>
            <Badge variant="secondary">{{ g.type }}</Badge>
            <span class="text-xs text-muted-foreground truncate">当前：{{ g.now || '-' }}</span>
          </div>
          <div class="flex items-center gap-2 shrink-0" @click.stop>
            <span class="text-xs text-muted-foreground">{{ g.all.length }} 项</span>
            <Button variant="outline" size="sm" :disabled="testingGroup[g.name]" @click="testGroup(g.name)">
              <Gauge :class="cn('h-3.5 w-3.5', testingGroup[g.name] && 'animate-spin')" />
              测速
            </Button>
          </div>
        </div>

        <!-- Nodes Grid -->
        <div
          v-if="!collapsed[g.name]"
          class="grid gap-2.5 border-t border-border bg-muted/20 p-3.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
        >
          <div
            v-for="nodeName in filteredNodes(g.all)"
            :key="nodeName"
            @click="selectNode(g.name, nodeName)"
            :class="
              cn(
                'relative flex flex-col justify-between rounded-lg border p-3 transition-all duration-150 cursor-pointer select-none active:scale-[0.97]',
                g.now === nodeName
                  ? 'border-primary bg-primary/10 shadow-xs ring-1 ring-primary/30'
                  : 'border-border bg-card hover:border-primary/40 hover:bg-accent/30',
                pulseKey === `${g.name}::${nodeName}` && 'ring-2 ring-primary/60 bg-primary/15 scale-[1.01]'
              )
            "
          >
            <div class="flex items-start justify-between gap-2">
              <div class="text-sm font-medium leading-snug line-clamp-2" :title="nodeName">
                {{ nodeName }}
              </div>
              <span
                v-if="g.now === nodeName"
                class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full bg-primary text-primary-foreground"
              >
                <Check class="h-2.5 w-2.5 stroke-[3]" />
              </span>
            </div>
            <div class="mt-2.5 flex items-center justify-between text-[11px]">
              <span class="uppercase text-muted-foreground font-mono">
                {{ proxiesMap[nodeName]?.type || 'Node' }}
              </span>
              <button
                type="button"
                @click.stop="testSingle(nodeName)"
                :class="cn('font-mono font-medium hover:underline cursor-pointer', delayClass(getDelay(nodeName)))"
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
