<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { ArrowUp, ArrowDown, Activity, ChevronDown, CloudDownload, Gauge, History, MemoryStick, RefreshCw, Eye, EyeOff } from 'lucide-vue-next'
import { api, type ExitIP, type SystemStatus, type Sample, type Snapshot } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import Switch from '@/components/ui/Switch.vue'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Trend from '@/components/Trend.vue'
import ResourceUpdates from '@/components/ResourceUpdates.vue'
import NetworkChecks from '@/components/NetworkChecks.vue'

const props = defineProps<{ status: SystemStatus }>()
const emit = defineEmits<{ changed: [] }>()
const profile = computed(() => props.status.summary)
const usage = computed(() => {
  const p = profile.value
  if (p?.sourceUsage?.length) return p.sourceUsage
  return p?.userInfo ? [{ ...p.userInfo, name: props.status.activeProfile }] : []
})
const updatedAt = computed(() => {
  const raw = profile.value?.lastUpdated || profile.value?.createdAt
  if (!raw) return '—'
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return '—'
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
})
const minutes = ref(5)
const samples = shallowRef<Sample[]>([])
const snapshot = shallowRef<Snapshot>()
const now = ref(0)
const disconnected = ref(false)
const latest = computed(() => {
  const p = samples.value.at(-1)
  return p && !disconnected.value && now.value - p.at < 5 ? p : null
})
let timer: number, refresh: number
let stopped = false
async function poll() {
  try {
    const res = await api.history(samples.value.at(-1)?.at || 0)
    if (stopped) return
    now.value = res.now
    snapshot.value = res
    samples.value = samples.value.concat(res.points).filter(p => p.at > res.now - 3600)
    disconnected.value = false
  } catch { disconnected.value = true }
  finally { if (!stopped) timer = window.setTimeout(poll, document.hidden ? 10000 : 1000) }
}
onMounted(() => {
  poll()
  emit('changed')
  refresh = window.setInterval(() => emit('changed'), 10000)
})
onUnmounted(() => {
  stopped = true
  clearInterval(refresh)
  clearTimeout(timer)
})
const stats = computed(() => [
  { label: '上传速度', icon: ArrowUp, value: latest.value ? formatBytes(latest.value.up) + '/s' : '—' },
  { label: '下载速度', icon: ArrowDown, value: latest.value ? formatBytes(latest.value.down) + '/s' : '—' },
  { label: '活跃连接', icon: Activity, value: latest.value && latest.value.tcp >= 0 ? latest.value.tcp + latest.value.udp : '—' },
  { label: '内核内存', icon: MemoryStick, value: latest.value && snapshot.value?.memory ? formatBytes(snapshot.value.memory) : '—' },
])
const uptime = computed(() => {
  const s = props.status.mihomo.uptime || 0
  return s < 60 ? s + ' 秒' : (s >= 86400 ? Math.floor(s / 86400) + ' 天 ' : '') + Math.floor(s / 3600) % 24 + ' 小时 ' + Math.floor(s / 60) % 60 + ' 分'
})

const exit = ref<ExitIP>()
const revealed = ref(false)
const loading = ref(false)
const failure = ref('')
const autoIP = ref(localStorage.getItem('mv_auto_ip') !== 'off')
const checked = computed(() => exit.value ? new Date(exit.value.checkedAt).toLocaleTimeString('zh-CN') : '')
const route = computed(() => [props.status.activeProfileId, props.status.settings.mode, props.status.exitRevision].join(':'))
const enabled = computed(() => autoIP.value && !!props.status.activeProfileId && props.status.mihomo.running)
const exitRefreshMs = 30000
let nextIP = 0
let clock: number

async function checkIP(auto = false) {
  if (loading.value || stopped) return
  const previous = route.value
  loading.value = true
  failure.value = ''
  revealed.value = false
  nextIP = Date.now() + exitRefreshMs
  try {
    const data = await api.exitIP(auto)
    if (previous === route.value && !stopped) {
      exit.value = data
      nextIP = Date.now() + Math.max(1000, exitRefreshMs - (data.ageMs || 0))
    }
  } catch (e: any) {
    failure.value = (exit.value ? '刷新失败，保留上次结果 · ' : '') + e.message
  } finally {
    loading.value = false
    if (previous !== route.value) nextIP = 0
    tickIP()
  }
}
function tickIP() {
  if (stopped || !enabled.value || document.hidden || loading.value) return
  if (Date.now() >= nextIP) void checkIP(true)
}
watch(autoIP, value => localStorage.setItem('mv_auto_ip', value ? 'on' : 'off'))
watch([route, enabled], () => {
  nextIP = 0
  revealed.value = false
  tickIP()
})
onMounted(() => {
  tickIP()
  clock = window.setInterval(tickIP, 1000)
  document.addEventListener('visibilitychange', tickIP)
})
onUnmounted(() => {
  clearInterval(clock)
  document.removeEventListener('visibilitychange', tickIP)
})
const masked = computed(() => {
  const addr = exit.value?.ip || ''
  return revealed.value ? addr : addr.includes(':') ? addr.split(':')[0] + ':••••:••••' : addr.replace(/\.\d+\.\d+\./, '.***.***.')
})
</script>

<template>
  <div class="space-y-5">
    <header class="flex flex-wrap items-center gap-3">
      <h1 class="text-2xl font-bold tracking-tight">总览</h1>
      <span class="flex items-center gap-2 rounded-full border px-3 py-1 text-xs">
        <span class="size-2 rounded-full" :class="status.mihomo.running ? 'bg-emerald-500' : 'bg-destructive'" />
        Mihomo · {{ status.mihomo.running ? '运行中' : '已停止' }} {{ status.mihomo.version }}
      </span>
      <ResourceUpdates :current="status.mihomo.version" :cached="status.coreVersions" @changed="emit('changed')">
        <template #default="{ open }">
          <button v-if="status.coreUpdate" type="button" class="update-tag" title="查看可安装的 Mihomo 稳定版" @click="open">
            <CloudDownload class="size-3.5" />更新 {{ status.coreUpdate }}
          </button>
        </template>
      </ResourceUpdates>
      <span v-if="disconnected" class="text-xs text-amber-500">统计暂时不可用，正在重试</span>
    </header>
    <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <Card v-for="(stat, i) in stats" :key="stat.label" class="p-3 sm:p-5">
        <div class="flex items-center gap-2 text-xs text-muted-foreground">
          <component :is="stat.icon" class="size-4" :class="i === 1 ? 'text-emerald-500' : 'text-primary'" />{{ stat.label }}
        </div>
        <p class="mt-3 text-lg font-semibold tabular-nums tracking-tight sm:text-2xl">{{ stat.value }}</p>
      </Card>
    </div>
    <div class="grid gap-4 lg:grid-cols-3">
      <Card class="min-w-0 p-5 lg:col-span-2">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="font-semibold">实时流量</h2>
          <div class="relative ml-auto">
            <select v-model.number="minutes" aria-label="统计时长" class="appearance-none rounded-lg border border-input bg-card py-[7px] pl-3 pr-8 text-xs leading-4 focus:outline-none focus:ring-2 focus:ring-ring">
              <option v-for="n in [1,5,10,30,60]" :key="n" :value="n">最近 {{ n === 60 ? '1 小时' : n + ' 分钟' }}</option>
            </select>
            <ChevronDown class="pointer-events-none absolute right-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          </div>
        </div>
        <Trend :samples="samples" :now="now" :minutes="minutes" />
        <div class="flex flex-wrap justify-between gap-2 text-base font-bold tracking-tight tabular-nums text-foreground">
          <span><b class="text-blue-500">●</b> 已上传 {{ snapshot ? formatBytes(snapshot.upload) : '—' }}</span>
          <span><b class="text-emerald-500">●</b> 已下载 {{ snapshot ? formatBytes(snapshot.download) : '—' }}</span>
        </div>
      </Card>
      <Card class="min-w-0 p-5">
        <div class="flex items-center justify-between"><h2 class="font-semibold">连接趋势</h2></div>
        <Trend :samples="samples" :now="now" :minutes="minutes" connections />
        <div class="flex justify-between text-base font-bold tracking-tight tabular-nums text-foreground">
          <span><b class="text-blue-500">●</b> TCP {{ latest && latest.tcp >= 0 ? latest.tcp : '—' }}</span>
          <span><b class="text-emerald-500">●</b> UDP {{ latest && latest.udp >= 0 ? latest.udp : '—' }}</span>
        </div>
      </Card>
    </div>

    <div class="grid gap-4 lg:grid-cols-2">
      <Card class="flex min-w-0 flex-col gap-4 p-5">
        <div class="flex min-h-8 items-center justify-between gap-2">
          <h2 class="font-semibold">当前配置</h2>
        </div>
        <div v-if="!profile" class="flex flex-1 items-center justify-center rounded-lg border border-dashed border-border bg-muted/20 p-4 text-sm text-muted-foreground">
          暂无启用的配置
        </div>
        <div v-else-if="!usage.length" class="flex flex-1 flex-col justify-between gap-3 rounded-lg border border-border bg-muted/40 p-4">
          <p class="break-all text-base font-semibold text-foreground">{{ status.activeProfile }}</p>
          <div class="flex items-center gap-2 text-sm font-medium tabular-nums text-foreground">
            <History class="size-4 shrink-0 text-muted-foreground" />
            <span>更新时间：{{ updatedAt }}</span>
          </div>
        </div>
        <div v-else-if="usage.length === 1" class="flex flex-1 flex-col justify-between gap-4 rounded-lg border border-border bg-muted/40 p-4">
          <div class="space-y-3">
            <div class="break-all text-base font-semibold text-foreground">{{ usage[0].name }}</div>
            <div v-if="usage[0].total" class="h-2 overflow-hidden rounded-full bg-background/80 dark:bg-background/50">
              <div class="h-full rounded-full bg-primary transition-all" :style="{ width: Math.min(100, ((usage[0].upload || 0) + (usage[0].download || 0)) * 100 / usage[0].total) + '%' }" />
            </div>
          </div>
          <div class="space-y-2.5 pt-1 text-sm font-medium tabular-nums text-foreground">
            <div class="flex items-center gap-2">
              <Gauge class="size-4 shrink-0 text-muted-foreground" />
              <span>
                已使用 / 总量：{{ formatBytes((usage[0].upload || 0) + (usage[0].download || 0)) }}
                <template v-if="usage[0].total"> / {{ formatBytes(usage[0].total) }}</template>
              </span>
            </div>
            <div class="flex items-center gap-2">
              <History class="size-4 shrink-0 text-muted-foreground" />
              <span>更新时间：{{ updatedAt }}</span>
            </div>
          </div>
        </div>
        <div v-else class="flex flex-1 flex-col justify-between gap-3 rounded-lg border border-border bg-muted/40 p-4">
          <div class="max-h-44 space-y-4 overflow-y-auto">
            <div v-for="u in usage" :key="u.name" class="space-y-2.5">
              <div class="break-all text-base font-semibold text-foreground">{{ u.name }}</div>
              <div v-if="u.total" class="h-2 overflow-hidden rounded-full bg-background/80 dark:bg-background/50">
                <div class="h-full rounded-full bg-primary transition-all" :style="{ width: Math.min(100, ((u.upload || 0) + (u.download || 0)) * 100 / u.total) + '%' }" />
              </div>
              <div class="flex items-center gap-2 pt-1 text-sm font-medium tabular-nums text-foreground">
                <Gauge class="size-4 shrink-0 text-muted-foreground" />
                <span>
                  已使用 / 总量：{{ formatBytes((u.upload || 0) + (u.download || 0)) }}
                  <template v-if="u.total"> / {{ formatBytes(u.total) }}</template>
                </span>
              </div>
            </div>
          </div>
          <div class="flex items-center gap-2 text-sm font-medium tabular-nums text-foreground">
            <History class="size-4 shrink-0 text-muted-foreground" />
            <span>更新时间：{{ updatedAt }}</span>
          </div>
        </div>
      </Card>
      <NetworkChecks />
    </div>
    <Card class="grid gap-5 p-5 text-sm lg:grid-cols-2">
      <div class="min-w-0 space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="text-base font-semibold">出口 IP 信息</h2>
          <div class="flex items-center gap-2 text-xs">
            <span>自动刷新</span><Switch v-model="autoIP" aria-label="自动刷新出口 IP" />
            <Button variant="outline" size="sm" :disabled="loading" @click="checkIP()">
              <RefreshCw :class="['size-3.5', loading && 'animate-spin']" />{{ exit ? '刷新' : '查询出口' }}
            </Button>
          </div>
        </div>
        <div v-if="exit" class="grid grid-cols-2 gap-3 text-sm">
          <button type="button" class="flex min-w-0 cursor-pointer items-center gap-2 break-all text-left font-medium tabular-nums transition-colors hover:text-primary" aria-label="显示或隐藏 IP 地址" @click="revealed = !revealed">{{ masked }}<component :is="revealed ? EyeOff : Eye" class="size-4 shrink-0 text-muted-foreground" /></button>
          <span class="font-medium">{{ [exit.country,exit.city || exit.region].filter(Boolean).join(' · ') }}</span>
          <span class="break-words text-muted-foreground">{{ exit.isp || '未知运营商' }}</span><span class="tabular-nums text-muted-foreground">AS{{ exit.asn || '—' }}</span>
          <span class="text-xs text-muted-foreground">{{ exit.timezone }}</span><span class="text-xs tabular-nums text-muted-foreground">查询于 {{ checked }}</span>
        </div>
        <p v-if="failure" class="text-xs text-amber-600 dark:text-amber-400" role="status">{{ failure }}</p>
      </div>
      <div class="grid grid-cols-2 gap-4 border-t pt-4 lg:border-t-0 lg:border-l lg:pt-0 lg:pl-6">
        <div v-for="(v,k) in { 内核运行时间: uptime, 混合端口: status.settings.mixedPort, 面板版本: status.appVersion, 运行架构: status.arch?.toUpperCase() }" :key="k">
          <p class="mb-1 text-xs text-muted-foreground">{{ k }}</p>
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-lg font-bold tracking-tight tabular-nums text-foreground">{{ v }}</span>
            <a v-if="k === '面板版本' && status.panelUpdate" class="update-tag"
              :href="'https://github.com/fluxorb/clash-one/releases/tag/' + encodeURIComponent(status.panelUpdate)"
              target="_blank" rel="noopener noreferrer" title="查看面板发布说明">更新 {{ status.panelUpdate }} ↗</a>
          </div>
        </div>
      </div>
    </Card>
  </div>
</template>

<style scoped>
.update-tag {
  display: inline-flex;
  align-items: center;
  gap: 0.375rem;
  padding: 0.25rem 0.625rem;
  border: 1px solid #f5d579;
  border-radius: 0.5rem;
  font-size: 0.75rem;
  font-weight: 500;
  color: #905200;
  background: #fff3bf;
  cursor: pointer;
}
.update-tag:hover { background: #ffe88a; }
.dark .update-tag { color: #ffc44e; background: #332508; border-color: #584009; }
.dark .update-tag:hover { background: #49340a; }
</style>
