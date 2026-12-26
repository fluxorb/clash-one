<script setup lang="ts">
import { watch, onUnmounted, ref } from 'vue'
import {
  Activity,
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
import { cn, formatBytes } from '@/lib/utils'
import { wsUrl, type SystemStatus } from '@/lib/api'

export type NavTab = 'overview' | 'proxies' | 'profiles' | 'connections' | 'rules' | 'logs' | 'settings'

const props = defineProps<{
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
  { id: 'connections', label: '连接', icon: Activity },
  { id: 'rules', label: '规则', icon: Shield },
  { id: 'logs', label: '日志', icon: ScrollText },
  { id: 'settings', label: '设置', icon: Settings },
]

const upSpeed = ref(0)
const downSpeed = ref(0)
let ws: WebSocket | null = null
let reconnectTimer: number | null = null

function connectTraffic() {
  try {
    ws = new WebSocket(wsUrl('/api/mihomo/traffic'))
    ws.onmessage = (ev) => {
      try {
        const d = JSON.parse(ev.data)
        upSpeed.value = d.up || 0
        downSpeed.value = d.down || 0
      } catch {}
    }
    ws.onclose = () => {
      upSpeed.value = downSpeed.value = 0
      reconnectTimer = window.setTimeout(connectTraffic, 4000)
    }
  } catch {}
}

function disconnectTraffic() {
  if (reconnectTimer) clearTimeout(reconnectTimer)
  if (ws) ws.onclose = null
  ws?.close()
}
watch(() => props.activeTab === 'overview', hidden => {
  if (hidden) disconnectTraffic()
  else connectTraffic()
}, { immediate: true })
onUnmounted(disconnectTraffic)
</script>

<template>
  <aside class="flex h-full w-16 md:w-60 overflow-y-auto shrink-0 flex-col border-r border-border bg-card/80 backdrop-blur-sm select-none">
    <!-- Brand (Icon + App Name only) -->
    <div class="flex items-center gap-3 px-3 md:px-5 py-5">
      <div class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#0f172a] border border-white/10 shadow-sm">
        <svg class="h-7 w-7" viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg">
          <defs>
            <linearGradient id="co-orbit" x1="10" y1="10" x2="54" y2="54" gradientUnits="userSpaceOnUse">
              <stop stop-color="#22d3ee" />
              <stop offset="0.5" stop-color="#3b82f6" />
              <stop offset="1" stop-color="#6366f1" />
            </linearGradient>
          </defs>
          <ellipse cx="32" cy="32" rx="22" ry="11" transform="rotate(-32 32 32)" stroke="url(#co-orbit)" stroke-width="3.8" />
          <ellipse cx="32" cy="32" rx="22" ry="11" transform="rotate(32 32 32)" stroke="url(#co-orbit)" stroke-opacity="0.45" stroke-width="2.8" />
          <path d="M32 22L40 32L32 42L24 32L32 22Z" fill="url(#co-orbit)" />
          <circle cx="14" cy="21" r="4" fill="#22d3ee" />
          <circle cx="50" cy="21" r="3.5" fill="#818cf8" />
          <circle cx="50" cy="43" r="4" fill="#38bdf8" />
        </svg>
      </div>
      <div class="hidden md:block font-semibold text-base tracking-tight truncate">Clash One</div>
    </div>

    <!-- Navigation -->
    <nav class="flex-1 space-y-1 px-3 py-2">
      <button
        v-for="item in navItems"
        :key="item.id" :title="item.label" :aria-label="item.label"
        type="button"
        @click="emit('update:activeTab', item.id)"
        :class="
          cn(
            'flex w-full items-center justify-between rounded-lg px-3 py-2.5 text-sm font-medium transition-all cursor-pointer',
            activeTab === item.id
              ? 'bg-primary text-primary-foreground shadow-xs'
              : 'text-muted-foreground hover:bg-accent hover:text-foreground'
          )
        "
      >
        <span class="flex items-center gap-3">
          <component :is="item.icon" class="h-4 w-4" />
          <span class="hidden md:inline">{{ item.label }}</span>
        </span>
        <span
          v-if="item.id === 'profiles' && status?.profileCount"
          :class="
            cn(
              'hidden md:inline rounded-full px-1.5 py-0.5 text-[11px] leading-none',
              activeTab === item.id ? 'bg-primary-foreground/20 text-primary-foreground' : 'bg-muted text-muted-foreground'
            )
          "
        >
          {{ status.profileCount }}
        </span>
      </button>
    </nav>

    <!-- Realtime Traffic -->
    <div v-if="activeTab !== 'overview'" class="hidden md:block mx-3 mb-3 rounded-xl border border-border bg-background/70 p-3 space-y-1.5">
      <div class="flex items-center justify-between text-xs">
        <span class="flex items-center gap-1 text-muted-foreground">
          <ArrowUp class="h-3.5 w-3.5 text-sky-500" /> 上传
        </span>
        <span class="font-mono font-medium">{{ formatBytes(upSpeed) }}/s</span>
      </div>
      <div class="flex items-center justify-between text-xs">
        <span class="flex items-center gap-1 text-muted-foreground">
          <ArrowDown class="h-3.5 w-3.5 text-emerald-500" /> 下载
        </span>
        <span class="font-mono font-medium">{{ formatBytes(downSpeed) }}/s</span>
      </div>
      <div v-if="status?.settings.mixedPort" class="pt-1.5 mt-1.5 border-t border-border flex items-center justify-between text-[11px] text-muted-foreground">
        <span>混合端口</span>
        <span class="font-mono text-foreground">:{{ status.settings.mixedPort }}</span>
      </div>
    </div>

    <!-- Bottom bar -->
    <div class="flex flex-col md:flex-row items-center justify-between border-t border-border px-4 py-3">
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
