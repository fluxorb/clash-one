<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import ProxyUsersView from '@/views/ProxyUsersView.vue'
import { stopMonitoring } from '@/lib/live'
import { Toaster } from 'vue-sonner'
import { toast } from '@/lib/toast'
import Sidebar, { type NavTab } from '@/components/layout/Sidebar.vue'
import WelcomeTour from '@/components/WelcomeTour.vue'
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
const guiding = ref(false)
const dark = ref(false)
const theme = ref<'light' | 'dark' | 'system'>('light')
let systemTheme: MediaQueryList | undefined
const tourStep = ref(0)
let returnTab: NavTab = 'profiles'
const authenticated = ref(false)
const ready = ref(false)
const setup = ref(false)
const username = ref('admin')
const confirmation = ref('')
const remember = ref(false)
const error = ref('')
const password = ref('')
const loggingIn = ref(false)
const fieldErrors = reactive({
  username: '',
  password: '',
  confirmation: '',
})

function clearFieldErrors() {
  fieldErrors.username = ''
  fieldErrors.password = ''
  fieldErrors.confirmation = ''
}

function applyTheme() {
  const isDark = theme.value === 'dark' || (theme.value === 'system' && !!systemTheme?.matches)
  dark.value = isDark
  document.documentElement.classList.toggle('dark', isDark)
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', isDark ? '#0f141c' : '#f9fafb')
}

function selectTheme(mode: typeof theme.value) {
  theme.value = mode
  applyTheme()
  try { localStorage.setItem('mv_theme', mode) } catch { /* 当前会话仍可切换 */ }
}

function toggleDark() {
  selectTheme(dark.value ? 'light' : 'dark')
}

function showTour(step: number) {
  if (!tourStep.value) returnTab = activeTab.value
  tourStep.value = step
  activeTab.value = step === 1 || step === 5 ? 'overview' : step === 4 ? 'settings' : 'profiles'
}

function endTour(start = false) {
  tourStep.value = 0
  activeTab.value = start ? 'profiles' : returnTab
}

async function loadStatus(initial = false) {
  try {
    const next = await api.systemStatus()
    if (authenticated.value || initial) {
      status.value = next
      if (!next.settings.proxyAuthEnabled) {
        guiding.value = false
        if (activeTab.value === 'users') activeTab.value = 'settings'
      }
      if (initial) activeTab.value = next.profileCount > 0 ? 'overview' : 'profiles'
    }
  } catch {}
}

function startGuide() {
  if (authenticated.value && activeTab.value === 'settings' && status.value) {
    status.value.settings.proxyAuthEnabled = true
    guiding.value = true
  }
  void loadStatus()
}

async function initAuth() {
  error.value = ''
  try {
    const res = await api.authStatus()
    setup.value = res.setup
    if (res.authenticated) await loadStatus(true)
    authenticated.value = res.authenticated
    ready.value = true
  } catch { error.value = '无法连接管理面板，请重试' }
}

async function handleLogin() {
  if (loggingIn.value) return
  clearFieldErrors()
  error.value = ''
  let hasError = false
  if (!username.value.trim()) {
    fieldErrors.username = '请输入用户名'
    hasError = true
  }
  if (!password.value) {
    fieldErrors.password = '请输入密码'
    hasError = true
  } else if (setup.value && password.value.trim().length < 8) {
    fieldErrors.password = '密码至少 8 个字符'
    hasError = true
  }
  if (setup.value) {
    if (!confirmation.value) {
      fieldErrors.confirmation = '请再次输入密码'
      hasError = true
    } else if (password.value !== confirmation.value) {
      fieldErrors.confirmation = '两次输入的密码不一致'
      hasError = true
    }
  }
  if (hasError) return
  loggingIn.value = true
  try {
    await api.authenticate(setup.value, { username: username.value, password: password.value, remember: remember.value })
    await loadStatus(true)
    authenticated.value = true
    toast.success(setup.value ? '管理员已创建' : '登录成功')
    if (setup.value && status.value) showTour(1)
    setup.value = false
    password.value = confirmation.value = ''
  } catch (e: any) {
    error.value = e.message
  } finally { loggingIn.value = false }
}

function expire() {
  if (!authenticated.value) return
  stopMonitoring()
  tourStep.value = 0
  guiding.value = false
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
  systemTheme = window.matchMedia('(prefers-color-scheme: dark)')
  try {
    const saved = localStorage.getItem('mv_theme')
    if (saved === 'dark' || saved === 'system') theme.value = saved
  } catch { /* 默认浅色 */ }
  applyTheme()
  systemTheme.addEventListener('change', applyTheme)
  window.addEventListener('session-expired', expire)
  initAuth()
})
onUnmounted(stopMonitoring)
onUnmounted(() => systemTheme?.removeEventListener('change', applyTheme))
onUnmounted(() => window.removeEventListener('session-expired', expire))
</script>

<template>
  <Toaster position="bottom-right" expand :visible-toasts="3" :gap="10" :theme="dark ? 'dark' : 'light'" />

  <div v-if="!authenticated" class="flex min-h-dvh items-center justify-center bg-background p-4">
    <Card class="w-full max-w-sm p-6 space-y-5">
      <div class="text-center space-y-2">
        <img src="/favicon.svg" alt="" class="mx-auto size-20 dark:brightness-125" />
        <h1 class="text-xl font-bold">Clash One</h1>
        <p class="text-xs text-muted-foreground">{{ setup ? '首次使用 · 创建管理员账号' : '登录管理面板' }}</p>
      </div>
      <div v-if="!ready" class="text-center text-sm">
        <Button v-if="error" variant="outline" @click="initAuth">{{ error }}</Button>
        <span v-else>正在连接…</span>
      </div>
      <form v-else class="space-y-4" novalidate @submit.prevent="handleLogin">
        <div class="field">
          <label>用户名</label>
          <input v-model.trim="username" autocomplete="username" maxlength="48" placeholder="请输入用户名"
            :class="{ 'is-invalid': fieldErrors.username }" @input="fieldErrors.username = ''; error = ''" />
          <p v-if="fieldErrors.username" class="field-error">{{ fieldErrors.username }}</p>
        </div>
        <div class="field">
          <label>登录密码</label>
          <input v-model="password" type="password" :autocomplete="setup ? 'new-password' : 'current-password'"
            :placeholder="setup ? '至少 8 个字符' : '请输入密码'"
            :class="{ 'is-invalid': fieldErrors.password }" @input="fieldErrors.password = ''; error = ''" />
          <p v-if="fieldErrors.password" class="field-error">{{ fieldErrors.password }}</p>
        </div>
        <div v-if="setup" class="field">
          <label>确认密码</label>
          <input v-model="confirmation" type="password" autocomplete="new-password" placeholder="请再次输入密码"
            :class="{ 'is-invalid': fieldErrors.confirmation }" @input="fieldErrors.confirmation = ''; error = ''" />
          <p v-if="fieldErrors.confirmation" class="field-error">{{ fieldErrors.confirmation }}</p>
        </div>
        <label class="flex items-center gap-2"><input v-model="remember" type="checkbox" class="accent-primary" />记住登录状态</label>
        <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
        <Button type="submit" class="w-full" :disabled="loggingIn">{{ loggingIn ? '验证中…' : setup ? '创建管理员账号' : '登录' }}</Button>
      </form>
    </Card>
  </div>

  <!-- Main Clash Verge Layout -->
  <div v-else class="flex h-dvh w-full flex-col md:flex-row overflow-hidden bg-background text-foreground">
    <Sidebar
      v-model:activeTab="activeTab"
      :status="status"
      :dark="dark"
      :auth-required="true"
      :guide="guiding && activeTab === 'settings'"
      @toggle-dark="toggleDark"
      @logout="handleLogout"
    />

    <main :key="activeTab" class="min-h-0 min-w-0 flex-1 overflow-y-auto p-3 pb-[max(1rem,env(safe-area-inset-bottom))] sm:p-5 lg:p-6">
      <div class="view-enter w-full">
        <OverviewView v-if="activeTab === 'overview' && authenticated && status" :status="status"
          @changed="loadStatus" />
        <ProxiesView v-else-if="activeTab === 'proxies'" :current-mode="status?.settings.mode" @mode-changed="loadStatus()" />
        <ProfilesView v-else-if="activeTab === 'profiles'" @changed="loadStatus" />
        <ProxyUsersView v-else-if="activeTab === 'users' && status?.settings.proxyAuthEnabled" :guide="guiding"
          @back="activeTab = 'settings'" @finish="guiding = false" @changed="loadStatus()" />
        <ConnectionsView v-else-if="activeTab === 'connections'" />
        <RulesView v-else-if="activeTab === 'rules'" />
        <LogsView v-else-if="activeTab === 'logs'" />
        <SettingsView v-else-if="activeTab === 'settings'" :status="status" :theme="theme"
          @theme="selectTheme" @tour="showTour(1)" @changed="loadStatus" @guide="startGuide" />
      </div>
    </main>
    <WelcomeTour v-if="tourStep" :key="tourStep" :step="tourStep" :configured="!!status?.profileCount"
      @move="showTour" @exit="endTour" />
  </div>
</template>

<style scoped>
.field { display: grid; gap: 6px; }
label { display: block; font-size: 0.875rem; }
label.flex { display: flex; }
input:not([type=checkbox]) {
  display: block; width: 100%; padding: 10px 12px;
  border: 1px solid var(--input); border-radius: 8px; background: var(--background);
}
input:not([type=checkbox]):focus { outline: none; box-shadow: 0 0 0 2px var(--ring); }
input.is-invalid { border-color: var(--destructive); box-shadow: 0 0 0 2px color-mix(in oklab, var(--destructive) 25%, transparent); }
.field-error { font-size: 0.75rem; color: var(--destructive); }
</style>
