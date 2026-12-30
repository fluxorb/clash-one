<script setup lang="ts">
import { computed, ref } from 'vue'
import { Check, Copy, RefreshCw } from 'lucide-vue-next'
import Switch from '@/components/ui/Switch.vue'
import { api, type Settings } from '@/lib/api'
import { toast } from '@/lib/toast'

const props = defineProps<{ saved: Settings & { proxyPassword?: string }; disabled: boolean }>()
const enabled = ref(!!props.saved.proxyAuthEnabled)
const username = ref(props.saved.proxyUsername || 'clash')
const password = ref(props.saved.proxyPassword ?? '')
const generating = ref(false)
const copied = ref(false)
const error = ref('')
const dirty = computed(() => enabled.value !== !!props.saved.proxyAuthEnabled ||
  (enabled.value && (username.value !== props.saved.proxyUsername || password.value !== (props.saved.proxyPassword ?? ''))))

async function generate() {
  if (generating.value) return
  generating.value = true
  try {
    password.value = (await api.newProxyPassword()).password
    copied.value = false
    error.value = ''
  } catch {
    error.value = '生成失败，请重试或手动输入密码'
  } finally {
    generating.value = false
  }
}

function toggle(value: boolean) {
  enabled.value = value
  copied.value = false
  error.value = ''
  if (value && !props.saved.proxyPasswordSet && !password.value) void generate()
}

async function copy() {
  try {
    await navigator.clipboard.writeText(password.value)
    copied.value = true
    toast.success('已复制代理密码')
  } catch {
    toast.error('复制失败，请手动复制')
  }
}

function changes() {
  if (generating.value) return null
  if (!dirty.value && !(enabled.value && !props.saved.proxyPasswordSet)) return {}
  if (!enabled.value) {
    return window.confirm('关闭后，所有可访问该端口的客户端均可免密使用。保存后将删除代理凭据，确定关闭？')
      ? { proxyAuthEnabled: false } : null
  }
  if (!/^[a-zA-Z0-9._-]{1,64}$/.test(username.value)) {
    error.value = '用户名须为 1 至 64 位字母、数字、点、下划线或短横线'
    return null
  }
  if (!/^[!-9;-~]{10,128}$/.test(password.value)) {
    error.value = '密码须为 10 至 128 位可打印 ASCII 字符，不含冒号或空格'
    return null
  }
  if (props.saved.legacyProxyAuth && !window.confirm('确认由面板统一接管所有订阅的代理认证？原配置的认证和免验证网段将不再生效。')) return null
  return { proxyAuthEnabled: true, proxyUsername: username.value, proxyPassword: password.value === props.saved.proxyPassword ? undefined : password.value,
    takeOverProxyAuth: !!props.saved.legacyProxyAuth }
}

defineExpose({ dirty, generating, changes })
</script>

<template>
  <fieldset class="min-w-0 space-y-3 rounded-lg border border-border p-3" :disabled="disabled || generating">
    <div class="flex items-center justify-between gap-4">
      <div>
        <div class="text-sm font-medium">代理身份认证</div>
        <p class="text-xs text-muted-foreground mt-1">HTTP 和 SOCKS5 共用一组凭据，与面板登录账号无关</p>
      </div>
      <Switch :model-value="enabled" @update:model-value="toggle" :disabled="disabled || generating" aria-label="代理身份认证" />
    </div>
    <p v-if="saved.legacyProxyAuth" class="text-xs text-amber-600">当前由配置文件管理认证。开启后将由面板统一管理。</p>
    <template v-if="enabled">
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="space-y-1.5 text-sm">
          <span>代理用户名</span>
          <input v-model="username" maxlength="64" autocomplete="off" spellcheck="false" @input="error = ''"
            class="h-9 w-full rounded-lg border border-input bg-background px-3 font-mono focus:outline-none focus:ring-2 focus:ring-ring" />
        </label>
        <div class="space-y-1.5 text-sm">
          <div class="flex items-center justify-between gap-2">
            <label for="proxy-password">代理密码</label>
            <button type="button" @click="generate" class="inline-flex items-center gap-1 text-xs text-primary">
              <RefreshCw class="size-3" :class="{ 'animate-spin': generating }" />随机生成
            </button>
          </div>
          <div class="flex items-center rounded-lg border border-input bg-background focus-within:ring-2 focus-within:ring-ring">
            <input id="proxy-password" v-model="password" type="text" maxlength="128"
              placeholder="至少 10 位" autocomplete="off" autocapitalize="none" spellcheck="false"
              class="h-9 min-w-0 flex-1 bg-transparent px-3 font-mono outline-none" @input="copied = false; error = ''" />
            <button type="button" class="p-2 disabled:opacity-40" :disabled="!password" @click="copy" aria-label="复制代理密码">
              <component :is="copied ? Check : Copy" class="size-4" />
            </button>
          </div>
        </div>
      </div>
      <p v-if="saved.proxyAuthEnabled && !saved.proxyPasswordSet" class="text-xs text-destructive">凭据不可用，已暂停混合代理。请重设密码。</p>
      <p v-if="error" class="text-xs text-destructive" role="alert">{{ error }}</p>
    </template>
  </fieldset>
</template>
