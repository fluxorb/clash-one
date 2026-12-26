<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { Toaster } from 'vue-sonner'
import { toast } from '@/lib/toast'
import { Lock } from 'lucide-vue-next'
import Sidebar, { type NavTab } from '@/components/layout/Sidebar.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import OverviewView from '@/views/OverviewView.vue'
import ProxiesView from '@/views/ProxiesView.vue'
import ProfilesView from '@/views/ProfilesView.vue'
import ConnectionsView from '@/views/ConnectionsView.vue'
import RulesView from '@/views/RulesView.vue'
import LogsView from '@/views/LogsView.vue'
import SettingsView from '@/views/SettingsView.vue'
import { api, type SystemStatus } from '@/lib/api'

const activeTab = ref<NavTab>('overview')
const status = ref<SystemStatus | null>(null)
const dark = ref(false)
const authenticated = ref(false)
const ready = ref(false)
const setup = ref(false)
const username = ref('admin')
const code = ref('')
const confirmation = ref('')
const remember = ref(false)
const error = ref('')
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
    const next = await api.systemStatus()
    if (authenticated.value) status.value = next

  } catch {}
}

async function initAuth() {
  error.value = ''
  try {
    const res = await api.authStatus()
    setup.value = res.setup
    authenticated.value = res.authenticated
    ready.value = true
    if (authenticated.value) await loadStatus()
  } catch { error.value = '无法连接管理面板，请重试' }
}

async function handleLogin() {
  if (loggingIn.value) return
  if (setup.value && password.value !== confirmation.value) {
    error.value = '两次输入的密码不一致'
    return
  }
  loggingIn.value = true
  error.value = ''
  try {
    await api.authenticate(setup.value, { username: username.value, password: password.value, code: code.value, remember: remember.value })
    authenticated.value = true
    toast.success(setup.value ? '管理员已创建' : '登录成功')
    setup.value = false
    password.value = confirmation.value = code.value = ''
    await loadStatus()
  } catch (e: any) {
    error.value = e.message
  } finally { loggingIn.value = false }
}

function expire() {
  if (!authenticated.value) return
  status.value = null
  authenticated.value = false
  activeTab.value = 'overview'
  error.value = '登录已失效，请重新登录'
}

async function handleLogout() {
  await api.logout()
  expire()
  error.value = ''
  toast.info('已退出登录')
}

onMounted(() => {
  const saved = localStorage.getItem('mv_theme')
  const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
  applyTheme(saved ? saved === 'dark' : prefersDark)
  window.addEventListener('session-expired', expire)
  initAuth()
})
onUnmounted(() => window.removeEventListener('session-expired', expire))
</script>

<template>
  <Toaster position="bottom-right" expand :visible-toasts="3" :gap="10" :theme="dark ? 'dark' : 'light'" />

  <div v-if="!authenticated" class="flex min-h-screen items-center justify-center bg-background p-4">
    <Card class="w-full max-w-sm p-6 space-y-5">
      <div class="text-center space-y-2">
        <div class="mx-auto flex h-11 w-11 items-center justify-center rounded-xl bg-primary/15 text-primary">
          <Lock class="h-5 w-5" />
        </div>
        <h1 class="text-xl font-bold">Clash One</h1>
        <p class="text-xs text-muted-foreground">{{ setup ? '首次使用 · 创建管理员账号' : '登录管理面板' }}</p>
      </div>
      <div v-if="!ready" class="text-center text-sm">
        <Button v-if="error" variant="outline" @click="initAuth">{{ error }}</Button>
        <span v-else>正在连接…</span>
      </div>
      <form v-else class="space-y-4" @submit.prevent="handleLogin">
        <template v-if="setup">
          <label>一次性初始化码<input v-model.trim="code" autocomplete="one-time-code" required placeholder="从容器启动日志中获取" /></label>
        </template>
        <label>用户名<input v-model.trim="username" autocomplete="username" required maxlength="48" placeholder="请输入用户名" /></label>
        <label>登录密码<input v-model="password" type="password" :autocomplete="setup ? 'new-password' : 'current-password'" required :placeholder="setup ? '至少 8 个字符' : '请输入密码'" /></label>
        <label v-if="setup">确认密码<input v-model="confirmation" type="password" autocomplete="new-password" required placeholder="请再次输入密码" /></label>
        <label class="flex items-center gap-2"><input v-model="remember" type="checkbox" class="accent-primary" />记住登录状态</label>
        <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
        <Button type="submit" class="w-full" :disabled="loggingIn">{{ loggingIn ? '验证中…' : setup ? '创建管理员账号' : '登录' }}</Button>
      </form>
    </Card>
  </div>

  <!-- Main Clash Verge Layout -->
  <div v-else class="flex h-screen w-screen overflow-hidden bg-background text-foreground">
    <Sidebar
      v-model:activeTab="activeTab"
      :status="status"
      :dark="dark"
      :auth-required="true"
      @toggle-dark="toggleDark"
      @logout="handleLogout"
    />

    <main class="min-w-0 flex-1 overflow-y-auto p-3 sm:p-6 lg:p-8">
      <div class="mx-auto max-w-7xl">
        <OverviewView v-if="activeTab === 'overview' && authenticated && status" :status="status"
          @changed="loadStatus" />
        <ProxiesView v-else-if="activeTab === 'proxies'" :current-mode="status?.settings.mode" @mode-changed="loadStatus" />
        <ProfilesView v-else-if="activeTab === 'profiles'" @changed="loadStatus" />
        <ConnectionsView v-else-if="activeTab === 'connections'" />
        <RulesView v-else-if="activeTab === 'rules'" />
        <LogsView v-else-if="activeTab === 'logs'" />
        <SettingsView v-else-if="activeTab === 'settings'" :status="status" @changed="loadStatus" />
      </div>
    </main>
  </div>
</template>

<style scoped>
label { display: block; font-size: 0.875rem; }
label.flex { display: flex; }
input:not([type=checkbox]) {
  display: block; width: 100%; margin-top: 6px; padding: 10px 12px;
  border: 1px solid var(--input); border-radius: 8px; background: var(--background);
}
</style>
