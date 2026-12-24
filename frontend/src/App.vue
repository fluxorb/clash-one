<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Toaster } from 'vue-sonner'
import { toast } from '@/lib/toast'
import { Lock } from 'lucide-vue-next'
import Sidebar, { type NavTab } from '@/components/layout/Sidebar.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import ProxiesView from '@/views/ProxiesView.vue'
import ProfilesView from '@/views/ProfilesView.vue'
import ConnectionsView from '@/views/ConnectionsView.vue'
import RulesView from '@/views/RulesView.vue'
import LogsView from '@/views/LogsView.vue'
import SettingsView from '@/views/SettingsView.vue'
import { api, type SystemStatus } from '@/lib/api'

const activeTab = ref<NavTab>('profiles')
const status = ref<SystemStatus | null>(null)
const dark = ref(false)
const authRequired = ref(false)
const authenticated = ref(true)
const password = ref('')
const loggingIn = ref(false)

function applyTheme(isDark: boolean) {
  dark.value = isDark
  document.documentElement.classList.toggle('dark', isDark)
  localStorage.setItem('mv_theme', isDark ? 'dark' : 'light')
}

function toggleDark() {
  applyTheme(!dark.value)
}

async function loadStatus() {
  try {
    status.value = await api.systemStatus()
    if (status.value.profileCount > 0 && activeTab.value === 'profiles' && !sessionStorage.getItem('mv_inited')) {
      activeTab.value = 'proxies'
      sessionStorage.setItem('mv_inited', '1')
    }
  } catch {}
}

async function initAuth() {
  try {
    const res = await api.authStatus()
    authRequired.value = res.authRequired
    authenticated.value = res.authenticated
    if (authenticated.value) {
      await loadStatus()
    }
  } catch {
    await loadStatus()
  }
}

async function handleLogin() {
  loggingIn.value = true
  try {
    await api.login(password.value)
    authenticated.value = true
    password.value = ''
    toast.success('登录成功')
    await loadStatus()
  } catch (e: any) {
    toast.error('登录失败', { description: e.message })
  } finally {
    loggingIn.value = false
  }
}

async function handleLogout() {
  await api.logout()
  authenticated.value = false
  toast.info('已退出登录')
}

onMounted(() => {
  const saved = localStorage.getItem('mv_theme')
  const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
  applyTheme(saved ? saved === 'dark' : prefersDark)
  initAuth()
})
</script>

<template>
  <Toaster position="bottom-right" expand :visible-toasts="3" :gap="10" :theme="dark ? 'dark' : 'light'" />

  <!-- Login Gate (only when WEB_PASSWORD is set) -->
  <div v-if="authRequired && !authenticated" class="flex min-h-screen items-center justify-center bg-background p-4">
    <Card class="w-full max-w-sm p-6 space-y-5">
      <div class="text-center space-y-2">
        <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-primary/15 text-primary">
          <Lock class="h-5 w-5" />
        </div>
        <h1 class="text-xl font-bold">Clash One</h1>
        <p class="text-xs text-muted-foreground">管理面板已开启密码保护，请输入访问密码</p>
      </div>
      <form class="space-y-3" @submit.prevent="handleLogin">
        <input
          v-model="password"
          type="password"
          placeholder="请输入访问密码"
          autofocus
          class="flex h-10 w-full rounded-lg border border-input bg-background px-3 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
        />
        <Button type="submit" class="w-full" :disabled="loggingIn">
          {{ loggingIn ? '验证中...' : '登录面板' }}
        </Button>
      </form>
    </Card>
  </div>

  <!-- Main Clash Verge Layout -->
  <div v-else class="flex h-screen w-screen overflow-hidden bg-background text-foreground">
    <Sidebar
      v-model:activeTab="activeTab"
      :status="status"
      :dark="dark"
      :auth-required="authRequired"
      @toggle-dark="toggleDark"
      @logout="handleLogout"
    />

    <main class="flex-1 overflow-y-auto p-6 lg:p-8">
      <div class="mx-auto max-w-7xl">
        <ProxiesView v-if="activeTab === 'proxies'" :current-mode="status?.settings.mode" @mode-changed="loadStatus" />
        <ProfilesView v-else-if="activeTab === 'profiles'" @changed="loadStatus" />
        <ConnectionsView v-else-if="activeTab === 'connections'" />
        <RulesView v-else-if="activeTab === 'rules'" />
        <LogsView v-else-if="activeTab === 'logs'" />
        <SettingsView v-else-if="activeTab === 'settings'" :status="status" @changed="loadStatus" />
      </div>
    </main>
  </div>
</template>
