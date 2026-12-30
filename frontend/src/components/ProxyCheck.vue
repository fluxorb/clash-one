<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type CheckResult, type ProxyDirectory } from '@/lib/api'
import Button from './ui/Button.vue'

const dir = ref<ProxyDirectory>()
const id = ref('')
const error = ref('')
const busy = ref(false)
const checks = ref<CheckResult[]>([])

async function load() {
  try {
    dir.value = await api.proxyUsers()
    id.value = dir.value.users.find(u => u.enabled)?.id || ''
    error.value = ''
  } catch (e: any) { error.value = e.message }
}
onMounted(load)
async function run() {
  busy.value = true
  error.value = ''
  checks.value = []
  try { checks.value = await api.selfCheck(id.value) }
  catch (e: any) { error.value = e.message }
  finally { busy.value = false }
}
</script>

<template>
  <div class="space-y-3">
    <div class="flex flex-wrap items-center gap-2">
      <select v-if="dir?.enabled" v-model="id" aria-label="自检账号" :disabled="busy" class="h-9 min-w-0 flex-1 rounded-lg border bg-background px-2 text-sm" @change="checks = []">
        <option v-for="user in dir.users.filter(u => u.enabled)" :key="user.id" :value="user.id">{{ user.username }}</option>
      </select>
      <span v-else-if="dir" class="mr-auto text-sm text-muted-foreground">{{ dir.legacy ? '由配置文件管理认证' : '免认证代理' }}</span>
      <Button v-if="!dir && error" size="sm" @click="load">重试</Button>
      <Button v-else size="sm" :disabled="busy || !dir || (dir.enabled && !id)" @click="run">{{ busy ? '检测中…' : '开始检测' }}</Button>
    </div>
    <p class="text-xs text-muted-foreground">从容器内部检测代理和网络。NAS 端口映射和防火墙需在客户端验证。</p>
    <p v-if="dir?.broken || error" role="alert" class="text-sm text-destructive">{{ error || '代理凭据不可用，请检查代理用户。' }}</p>
    <div class="divide-y divide-border text-xs" aria-live="polite">
      <div v-for="item in checks" :key="item.name" class="flex items-center justify-between gap-3 py-2">
        <span class="shrink-0" :title="item.name === '外网连通性' ? '检测地址 https://www.cloudflare.com/cdn-cgi/trace' : undefined">{{ item.name }}</span>
        <span class="text-right" :class="item.ok ? 'text-emerald-600 dark:text-emerald-400' : 'text-amber-600 dark:text-amber-400'">{{ item.message }}</span>
      </div>
    </div>
  </div>
</template>
