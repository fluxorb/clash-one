<script setup lang="ts">
import { watch, onMounted, onUnmounted, ref } from 'vue'
import {
  Activity, Users,
  LayoutDashboard,
  FileCode2,
  Globe,
  Moon,
  ScrollText,
  Settings,
  Shield,
  Sun,
  ArrowUp,
  ArrowDown,
  LogOut,
} from 'lucide-vue-next'
import ProxyGuide from '../ProxyGuide.vue'
import { cn, formatBytes } from '@/lib/utils'
import { stream } from '@/lib/live'
import type { SystemStatus } from '@/lib/api'

export type NavTab = 'overview' | 'proxies' | 'profiles' | 'users' | 'connections' | 'rules' | 'logs' | 'settings'

const props = defineProps<{
  guide?: boolean
  activeTab: NavTab
  status: SystemStatus | null
  dark: boolean
  authRequired: boolean
}>()

const emit = defineEmits<{
  (e: 'update:activeTab', tab: NavTab): void
  (e: 'toggle-dark'): void
  (e: 'logout'): void
}>()

const navItems: Array<{ id: NavTab; label: string; icon: any }> = [
  { id: 'overview', label: '总览', icon: LayoutDashboard },
  { id: 'proxies', label: '代理', icon: Globe },
  { id: 'profiles', label: '配置管理', icon: FileCode2 },
  { id: 'users', label: '代理用户', icon: Users },
  { id: 'connections', label: '连接', icon: Activity },
  { id: 'rules', label: '规则', icon: Shield },
  { id: 'logs', label: '日志', icon: ScrollText },
  { id: 'settings', label: '设置', icon: Settings },
]

const nav = ref<HTMLElement>()
let resizeObserver: ResizeObserver

function revealActive(smooth = false) {
  const bar = nav.value
  const current = bar?.querySelector<HTMLElement>('[aria-current="page"]')
  if (!bar || !current || bar.scrollWidth <= bar.clientWidth) return
  bar.scrollTo({
    left: current.offsetLeft - (bar.clientWidth - current.offsetWidth) / 2,
    behavior: smooth && !matchMedia('(prefers-reduced-motion: reduce)').matches ? 'smooth' : 'auto',
  })
}

onMounted(() => {
  resizeObserver = new ResizeObserver(() => revealActive())
  resizeObserver.observe(nav.value!)
})
onUnmounted(() => resizeObserver.disconnect())
watch(() => props.activeTab, () => revealActive(true), { flush: 'post' })

const desktop = matchMedia('(min-width: 48rem)')
const showTraffic = ref(desktop.matches)
function updateTrafficVisibility() {
  showTraffic.value = desktop.matches
}
onMounted(() => desktop.addEventListener('change', updateTrafficVisibility))
onUnmounted(() => desktop.removeEventListener('change', updateTrafficVisibility))

const upSpeed = ref(0)
const downSpeed = ref(0)
watch(() => !showTraffic.value || props.activeTab === 'overview', (hidden, _, cleanup) => {
  if (hidden) return
  const reset = () => { upSpeed.value = downSpeed.value = 0 }
  cleanup(stream('traffic', ref('连接中'), data => {
    upSpeed.value = data.up || 0
    downSpeed.value = data.down || 0
  }, reset, 4000))
}, { immediate: true })
</script>

<template>
  <aside class="flex shrink-0 flex-col border-border bg-card/90 select-none max-md:border-b max-md:pt-[env(safe-area-inset-top)] md:h-full md:w-60 md:overflow-y-auto md:border-r">
    <div class="flex items-center gap-2.5 px-3 pt-1 pb-0.5 md:px-5 md:py-4">
      <img src="/favicon.svg" alt="" class="size-10 shrink-0 md:size-13 dark:brightness-125" />
      <span class="text-lg font-semibold tracking-tight">Clash One</span>
      <div class="ml-auto flex items-center md:hidden">
        <button type="button" class="grid size-10 place-items-center rounded-full text-muted-foreground active:bg-accent"
          :aria-label="dark ? '浅色模式' : '深色模式'" @click="emit('toggle-dark')">
          <component :is="dark ? Sun : Moon" class="size-5" />
        </button>
        <button v-if="authRequired" type="button" aria-label="退出登录" @click="emit('logout')"
          class="grid size-10 place-items-center rounded-full text-muted-foreground active:bg-accent">
          <LogOut class="size-5" />
        </button>
      </div>
    </div>

    <nav ref="nav" aria-label="主菜单"
      class="relative flex gap-1 px-3 max-md:overflow-x-auto max-md:overscroll-x-contain max-md:pb-2 max-md:[scrollbar-width:none] max-md:[&::-webkit-scrollbar]:hidden md:flex-1 md:flex-col md:py-2">
      <button
        v-for="item in navItems.filter(item => item.id !== 'users' || status?.settings.proxyAuthEnabled)"
        :data-guide-target="item.id === 'users' ? 1 : undefined"
        :data-tour="'nav-' + item.id"
        :aria-describedby="guide && item.id === 'users' ? 'proxy-guide' : undefined"
        :key="item.id" :aria-current="activeTab === item.id ? 'page' : undefined"
        type="button"
        @click="emit('update:activeTab', item.id)"
        :class="cn(
          'flex shrink-0 cursor-pointer items-center justify-between rounded-full px-3 py-2.5 text-sm font-medium whitespace-nowrap transition-colors active:scale-[0.98] md:rounded-lg',
          activeTab === item.id
            ? 'bg-primary/10 text-primary ring-1 ring-primary/20 ring-inset md:bg-action md:text-primary-foreground md:shadow-xs md:ring-0'
            : 'text-muted-foreground hover:bg-accent hover:text-foreground'
        )"
      >
        <span class="flex items-center gap-1.5 md:gap-3">
          <component :is="item.icon" class="size-4 shrink-0" />
          {{ item.label }}
        </span>
        <span
          v-if="item.id === 'profiles' && status?.profileCount"
          :class="cn(
            'hidden md:inline rounded-full px-1.5 py-0.5 text-[11px] leading-none tabular-nums',
            activeTab === item.id ? 'bg-primary-foreground/20 text-primary-foreground dark:bg-black/20' : 'bg-muted text-muted-foreground'
          )"
        >
          {{ status.profileCount }}
        </span>
      </button>
    </nav>
    <ProxyGuide v-if="guide && status?.settings.proxyAuthEnabled" :step="1" />

    <!-- Realtime Traffic -->
    <div v-if="activeTab !== 'overview'" class="hidden md:block mx-3 mb-3 rounded-xl border border-border bg-background/70 p-3 space-y-1.5">
      <div class="flex items-center justify-between text-xs">
        <span class="flex items-center gap-1.5 text-muted-foreground">
          <ArrowUp class="h-3.5 w-3.5 text-sky-500" /> 上传
        </span>
        <span class="font-mono font-medium tabular-nums">{{ formatBytes(upSpeed) }}/s</span>
      </div>
      <div class="flex items-center justify-between text-xs">
        <span class="flex items-center gap-1.5 text-muted-foreground">
          <ArrowDown class="h-3.5 w-3.5 text-emerald-500" /> 下载
        </span>
        <span class="font-mono font-medium tabular-nums">{{ formatBytes(downSpeed) }}/s</span>
      </div>
      <div v-if="status?.settings.mixedPort" class="pt-1.5 mt-1.5 border-t border-border flex items-center justify-between text-[11px] text-muted-foreground">
        <span>混合端口</span>
        <span class="font-mono tabular-nums text-foreground">:{{ status.settings.mixedPort }}</span>
      </div>
    </div>

    <!-- Bottom bar -->
    <div class="hidden md:flex items-center justify-between gap-2 border-t border-border px-3 md:px-4 py-3">
      <button
        type="button"
        @click="emit('toggle-dark')"
        class="inline-flex items-center gap-2 rounded-lg px-2.5 py-1.5 text-xs font-medium text-muted-foreground hover:bg-accent hover:text-foreground transition-colors cursor-pointer"
      >
        <Sun v-if="dark" class="h-4 w-4" />
        <Moon v-else class="h-4 w-4" />
        <span class="sr-only md:not-sr-only">{{ dark ? '浅色模式' : '深色模式' }}</span>
      </button>
      <button
        v-if="authRequired"
        type="button"
        @click="emit('logout')"
        title="退出登录"
        class="rounded-lg p-1.5 text-muted-foreground hover:bg-accent hover:text-destructive transition-colors cursor-pointer"
      >
        <LogOut class="h-4 w-4" />
      </button>
    </div>
  </aside>
</template>
