<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { isLanIPv4, proxyEnvironment } from '@/lib/proxyEnv'
import { copyText } from '@/lib/clipboard'
import { toast } from '@/lib/toast'
import { Check, ChevronDown, Copy, Info, Loader2, RefreshCw, RotateCcw, Save } from 'lucide-vue-next'
import ProxyAuth from '@/components/ProxyAuth.vue'
import TrafficSettings from '@/components/TrafficSettings.vue'
import AccountSettings from '@/components/AccountSettings.vue'
import ResourceUpdates from '@/components/ResourceUpdates.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import Switch from '@/components/ui/Switch.vue'
import { api, type Settings, type SystemStatus } from '@/lib/api'

const props = defineProps<{ status?: SystemStatus | null }>()
const emit = defineEmits<{ (e: 'changed'): void }>()

const saving = ref(false)
const reloading = ref(false)
const restarting = ref(false)
const maintaining = ref(false)
const copied = ref('')
const proxyAuth = ref<InstanceType<typeof ProxyAuth>>()
const applied = ref<Settings & { proxyPassword?: string }>()
const hostIp = ref('')
const invalidHost = computed(() => !!hostIp.value && !isLanIPv4(hostIp.value))
const revision = ref(0)
const portError = ref('')
const savedSnapshot = ref('')
let copyTimer: ReturnType<typeof setTimeout> | null = null

const form = reactive<Settings>({
  mixedPort: 7890,
  directUpdates: false,
  autoGeo: false,
  geoDays: 7,
  geoTime: '04:00',
  allowLan: true,
  ipv6: false,
  mode: 'rule',
  logLevel: 'info',
  tunEnable: false,
  tunStack: 'mixed',
  unifiedDelay: true,
  tcpConcurrent: true,
  fakeIp: true,
  controllerSecret: '',
})

const proxyEnv = computed(() => proxyEnvironment(hostIp.value, applied.value))

const switches = [
  ['allowLan', '允许局域网设备连接 (allow-lan)', '开启后同局域网的电脑、手机或其他 Docker 容器均可使用代理'],
  ['tunEnable', '启用 TUN 模式（透明网关）', '需在 docker-compose 中启用 cap_add: NET_ADMIN 并挂载 /dev/net/tun'],
  ['fakeIp', '启用 Fake-IP DNS', '降低 DNS 解析延迟并提升分流准确性'],
  ['tcpConcurrent', 'TCP 并发连接 (tcp-concurrent)', '多 IP 并发握手以加快连接建立'],
  ['ipv6', '启用 IPv6', '无 IPv6 代理环境建议关闭以减少连接超时'],
] as const
const formKeys: Array<keyof Settings> = ['mixedPort', 'allowLan', 'ipv6', 'logLevel', 'tunEnable', 'tcpConcurrent', 'fakeIp']
function snapshotForm() {
  return JSON.stringify(formKeys.map((k) => form[k]))
}
const hasUnsavedChanges = computed(() => savedSnapshot.value !== '' && (proxyAuth.value?.dirty || hostIp.value !== (applied.value?.proxyHostIP ?? '') || snapshotForm() !== savedSnapshot.value))

async function load() {
  try {
    const { proxyPassword, ...s } = await api.getSettingsEditor()
    hostIp.value = s.proxyHostIP ?? ''
    copied.value = ''
    applied.value = { ...s, proxyPassword }
    revision.value++
    Object.assign(form, s)
    savedSnapshot.value = snapshotForm()
  } catch (e: any) {
    toast.error('读取设置失败', { description: e.message })
  }
}

async function save() {
  if (!applied.value || saving.value) return
  const port = Number(form.mixedPort)
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    portError.value = '请填写 1 至 65535 之间的有效端口号'
    return
  }
  portError.value = ''
  if (invalidHost.value) {
    document.getElementById('proxy-host-ip')?.focus()
    return
  }
  const auth = proxyAuth.value?.changes()
  if (!auth) return
  saving.value = true
  try {
    if (!proxyAuth.value?.dirty && snapshotForm() === savedSnapshot.value && hostIp.value !== (applied.value.proxyHostIP ?? '')) {
      const saved = await api.saveProxyHost(hostIp.value)
      applied.value.proxyHostIP = form.proxyHostIP = hostIp.value = saved.proxyHostIP
      toast.success(saved.proxyHostIP ? '宿主机 IP 已保存' : '宿主机 IP 已清除')
      emit('changed')
      return
    }
    const payload = { ...form }
    if (hostIp.value !== (applied.value.proxyHostIP ?? '')) payload.proxyHostIP = hostIp.value
    else delete payload.proxyHostIP
    delete payload.proxyAuthEnabled
    delete payload.proxyUsername
    const res = await api.updateSettings({ ...payload, ...auth })
    await load()
    if (res.reloadOk) {
      toast.success('设置已保存并热重载生效')
    } else {
      toast.warning('设置已保存，但热重载返回提示', { description: res.reloadError })
    }
    emit('changed')
  } catch (e: any) {
    toast.error('保存设置失败', { description: e.message })
  } finally {
    saving.value = false
  }
}

async function reloadCore() {
  reloading.value = true
  try {
    const res = await api.reloadCore()
    if (res.ok) {
      toast.success(res.message || '内核配置重载成功', { description: `耗时 ${res.durationMs}ms` })
    } else {
      toast.error('内核重载失败', { description: res.error })
    }
    emit('changed')
  } catch (e: any) {
    toast.error('重载请求异常', { description: e.message })
  } finally {
    reloading.value = false
  }
}

async function restartCore() {
  restarting.value = true
  try {
    const res = await api.restartCore()
    toast.success(res.message || 'mihomo 内核已重启')
    emit('changed')
  } catch (e: any) {
    toast.error('重启失败', { description: e.message })
  } finally {
    restarting.value = false
  }
}

async function copyEnv(label: string, text: string) {
  try {
    await copyText(text)
    copied.value = label
    if (copyTimer) clearTimeout(copyTimer)
    copyTimer = setTimeout(() => { copied.value = '' }, 1500)
    toast.success('已复制' + label)
  } catch {
    toast.error('复制失败，请手动选中复制')
  }
}

function onKeydown(e: KeyboardEvent) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    if (!saving.value && !maintaining.value) void save()
  }
}

onMounted(() => {
  load()
  window.addEventListener('keydown', onKeydown)
})
onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  if (copyTimer) clearTimeout(copyTimer)
})
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">系统与内核设置</h1>
        <p class="hidden md:block text-sm text-muted-foreground mt-0.5">修改端口、局域网共享、TUN 透明代理与 Geo 数据维护</p>
      </div>
      <Button :disabled="saving || maintaining || !applied || proxyAuth?.generating" @click="save" class="relative">
        <Loader2 v-if="saving" class="h-4 w-4 animate-spin" />
        <Save v-else class="h-4 w-4" />
        保存并应用
        <span
          v-if="hasUnsavedChanges && !saving"
          class="absolute -right-1 -top-1 flex h-2.5 w-2.5"
          title="有未保存的更改"
        >
          <span class="absolute inline-flex h-full w-full animate-ping rounded-full bg-amber-400 opacity-75" />
          <span class="relative inline-flex h-2.5 w-2.5 rounded-full bg-amber-500 ring-2 ring-background" />
        </span>
      </Button>
    </div>

    <div class="grid grid-cols-1 gap-5 xl:grid-cols-2 xl:items-start">
      <!-- Network Settings -->
      <Card class="p-5 space-y-4">
      <h2 class="font-semibold text-base">代理与网络</h2>
      <div class="grid gap-4 sm:grid-cols-2">
        <div class="space-y-1.5">
          <label class="text-sm font-medium">混合代理端口 (HTTP / SOCKS5)</label>
          <input
            v-model.number="form.mixedPort"
            type="number"
            min="1"
            max="65535"
            :aria-invalid="!!portError"
            :class="[
              'flex h-9 w-full rounded-lg border bg-background px-3 text-sm font-mono focus:outline-none focus:ring-2',
              portError
                ? 'border-destructive ring-2 ring-destructive/20 focus:ring-destructive/40'
                : 'border-input focus:ring-ring',
            ]"
            @input="portError = ''"
          />
          <p v-if="portError" class="text-xs text-destructive">{{ portError }}</p>
        </div>
        <div class="space-y-1.5">
          <label class="text-sm font-medium">日志级别</label>
          <div class="relative">
            <select
              v-model="form.logLevel"
              class="w-full appearance-none rounded-lg border border-input bg-background py-[7px] pl-3 pr-8 text-sm leading-5 focus:outline-none focus:ring-2 focus:ring-ring"
            >
              <option value="debug">debug</option>
              <option value="info">info</option>
              <option value="warning">warning</option>
              <option value="error">error</option>
              <option value="silent">silent</option>
            </select>
            <ChevronDown class="pointer-events-none absolute right-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
          </div>
        </div>
      </div>

      <ProxyAuth v-if="applied" ref="proxyAuth" :key="revision" :saved="applied" :disabled="saving || maintaining" />

      <div class="divide-y divide-border pt-2">
        <div v-for="[key, label, hint] in switches" :key="key"
          class="flex items-center justify-between gap-4 -mx-2 rounded-lg px-2 py-3 transition-colors hover:bg-muted/30">
          <div>
            <div class="text-sm font-medium">{{ label }}</div>
            <div class="text-xs text-muted-foreground">{{ hint }}</div>
          </div>
          <Switch v-model="form[key]" :aria-label="label" />
        </div>
      </div>
    </Card>

      <!-- Right Column: Account, Core, Updates, Docker Helper -->
      <div class="min-w-0 space-y-5">
        <!-- Account & Password -->
        <AccountSettings />
        <TrafficSettings />

        <!-- Core Maintenance & Version Info -->
        <Card class="p-5 space-y-4">
      <div class="flex items-center justify-between gap-2">
        <h2 class="font-semibold text-base flex items-center gap-2">
          <Info class="h-4 w-4 text-muted-foreground" />
          版本信息与内核维护
        </h2>
        <Badge v-if="props.status?.mihomo.running" variant="secondary" class="text-emerald-600 dark:text-emerald-400">
          内核运行中
        </Badge>
        <Badge v-else variant="outline" class="text-amber-600 dark:text-amber-400">
          内核未启动
        </Badge>
      </div>

      <div class="grid gap-3 sm:grid-cols-2">
        <div class="flex items-center justify-between rounded-lg border border-border bg-muted/30 px-3.5 py-2.5">
          <span class="text-xs text-muted-foreground">软件版本</span>
          <span class="font-mono text-sm font-semibold">Clash One {{ props.status?.appVersion || '—' }}</span>
        </div>
        <div class="flex items-center justify-between rounded-lg border border-border bg-muted/30 px-3.5 py-2.5">
          <span class="text-xs text-muted-foreground">Mihomo 内核版本</span>
          <span class="font-mono text-sm font-semibold">{{ props.status?.mihomo.version || '未知' }}</span>
        </div>
      </div>

      <div class="flex flex-wrap gap-3 pt-1">
        <Button variant="outline" :disabled="reloading || maintaining" @click="reloadCore">
          <RefreshCw :class="['h-4 w-4', reloading && 'animate-spin']" />
          重新生成并热重载配置
        </Button>
        <Button variant="secondary" :disabled="restarting || maintaining" @click="restartCore">
          <RotateCcw :class="['h-4 w-4', restarting && 'animate-spin']" />
          重启 Mihomo 内核
        </Button>
      </div>
    </Card>

    <Card class="flex flex-wrap items-center justify-between gap-3 p-5">
      <div>
        <h2 class="font-semibold">内核与数据库更新</h2>
        <p class="mt-1 text-xs text-muted-foreground">Mihomo {{ status?.mihomo.version }} · Geo 数据库 · 更新设置</p>
      </div>
      <ResourceUpdates v-model:busy="maintaining" :disabled="reloading || restarting || saving"
        :current="status?.mihomo.version" :cached="status?.coreVersions" @saved="Object.assign(form, $event)" @changed="emit('changed')" />
    </Card>

    <!-- Docker Proxy Helper -->
    <Card v-if="applied" class="p-5 space-y-3">
      <h2 class="font-semibold text-base">其他 Docker 容器代理环境变量</h2>
      <div class="space-y-1.5">
        <label for="proxy-host-ip" class="text-sm font-medium">宿主机 IP</label>
        <input id="proxy-host-ip" v-model.trim="hostIp" type="text" inputmode="decimal" autocomplete="off"
          :disabled="saving" :aria-invalid="invalidHost" placeholder="请输入 NAS 或宿主机的局域网 IPv4 地址"
          class="h-9 w-full rounded-lg border border-input bg-background px-3 text-sm font-mono outline-none focus:ring-2 focus:ring-ring aria-invalid:border-destructive"
          @input="copied = ''" />
        <p v-if="invalidHost" class="text-xs text-destructive" role="alert">请填写有效的局域网 IPv4 地址，不含协议和端口。</p>
        <p v-else-if="hostIp && hostIp !== applied.proxyHostIP" class="text-xs text-muted-foreground">点击「保存并应用」更新地址，无需重载内核。</p>
      </div>
      <p v-if="!applied.allowLan" class="text-sm text-muted-foreground">请先开启「允许局域网设备连接」并保存。</p>
      <p v-else-if="!hostIp || invalidHost" class="text-xs text-muted-foreground">填写宿主机 IP 后生成代理环境变量。</p>
      <p v-else-if="applied.legacyProxyAuth" class="text-sm text-muted-foreground">代理认证由配置文件管理，请使用配置中的凭据。</p>
      <p v-else-if="!proxyEnv" class="text-sm text-destructive">代理凭据不可用，请先重新设置。</p>
      <div v-else class="divide-y divide-border rounded-lg border border-border bg-muted/30">
        <div v-for="(value, name) in proxyEnv" :key="name"
          class="grid gap-1 p-2 sm:grid-cols-[9rem_minmax(0,1fr)] sm:gap-3">
          <div v-for="(text, field) in { 变量名: name, 变量值: value }" :key="field"
            class="flex min-w-0 items-center justify-between gap-2 px-1">
            <code class="select-text break-all text-xs">{{ text }}</code>
            <button type="button" class="shrink-0 rounded-md p-2 text-muted-foreground hover:bg-muted hover:text-foreground"
              :aria-label="'复制 ' + name + ' ' + field" :title="'复制' + field"
              @click="copyEnv(name + ' ' + field, text)">
              <Check v-if="copied === name + ' ' + field" class="h-4 w-4 text-emerald-500" />
              <Copy v-else class="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>
    </Card>
      </div>
    </div>
  </div>
</template>
