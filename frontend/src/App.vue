<script setup lang="ts">
import { onMounted, onUnmounted, reactive, ref } from 'vue'
import { Toaster } from 'vue-sonner'
import { toast } from '@/lib/toast'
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

function applyTheme(isDark: boolean) {
  dark.value = isDark
  document.documentElement.classList.toggle('dark', isDark)
  localStorage.setItem('mv_theme', isDark ? 'dark' : 'light')
}

function toggleDark() {
  applyTheme(!dark.value)
}

async function loadStatus(initial = false) {
  try {
    const next = await api.systemStatus()
    if (authenticated.value || initial) {
      status.value = next
      if (initial) activeTab.value = next.profileCount > 0 ? 'overview' : 'profiles'
    }
  } catch {}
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
    setup.value = false
    password.value = confirmation.value = ''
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
        <div class="mx-auto flex h-14 w-14 items-center justify-center rounded-2xl bg-[#0f172a] border border-white/10 shadow-sm">
          <svg class="h-10 w-10" viewBox="0 0 64 64" fill="none" xmlns="http://www.w3.org/2000/svg" aria-label="Clash One">
            <defs>
              <linearGradient id="co-auth-orbit" x1="10" y1="10" x2="54" y2="54" gradientUnits="userSpaceOnUse">
                <stop stop-color="#22d3ee" />
                <stop offset="0.5" stop-color="#3b82f6" />
                <stop offset="1" stop-color="#6366f1" />
              </linearGradient>
            </defs>
            <ellipse cx="32" cy="32" rx="22" ry="11" transform="rotate(-32 32 32)" stroke="url(#co-auth-orbit)" stroke-width="3.8" />
            <ellipse cx="32" cy="32" rx="22" ry="11" transform="rotate(32 32 32)" stroke="url(#co-auth-orbit)" stroke-opacity="0.45" stroke-width="2.8" />
            <path d="M32 22L40 32L32 42L24 32L32 22Z" fill="url(#co-auth-orbit)" />
            <circle cx="14" cy="21" r="4" fill="#22d3ee" />
            <circle cx="50" cy="21" r="3.5" fill="#818cf8" />
            <circle cx="50" cy="43" r="4" fill="#38bdf8" />
          </svg>
        </div>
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
