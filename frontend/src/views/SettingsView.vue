<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { toast } from '@/lib/toast'
import { ChevronDown, Copy, Info, Loader2, RefreshCw, RotateCcw, Save } from 'lucide-vue-next'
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
const portError = ref('')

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

const hostIp = computed(() => location.hostname || '127.0.0.1')
const proxyEnvSnippet = computed(
  () =>
    `HTTPS_PROXY=http://${hostIp.value}:${form.mixedPort}\nHTTP_PROXY=http://${hostIp.value}:${form.mixedPort}\nNO_PROXY=localhost,127.0.0.0/8,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`
)

async function load() {
  try {
    const s = await api.getSettings()
    Object.assign(form, s)
  } catch (e: any) {
    toast.error('读取设置失败', { description: e.message })
  }
}

async function save() {
  const port = Number(form.mixedPort)
  if (!Number.isInteger(port) || port < 1 || port > 65535) {
    portError.value = '请填写 1 至 65535 之间的有效端口号'
    return
  }
  portError.value = ''
  saving.value = true
  try {
    const res = await api.updateSettings({ ...form })
    Object.assign(form, res.settings)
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

async function copyEnv() {
  try {
    await navigator.clipboard.writeText(proxyEnvSnippet.value)
    toast.success('已复制容器通用代理环境变量')
  } catch {
    toast.error('复制失败，请手动选中复制')
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-6 max-w-4xl">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">系统与内核设置</h1>
        <p class="text-sm text-muted-foreground mt-0.5">修改端口、局域网共享、TUN 透明代理与 Geo 数据维护</p>
      </div>
      <Button :disabled="saving || maintaining" @click="save">
        <Loader2 v-if="saving" class="h-4 w-4 animate-spin" />
        <Save v-else class="h-4 w-4" />
        保存并应用
      </Button>
    </div>

    <!-- Account & Password -->
    <AccountSettings />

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

      <div class="divide-y divide-border pt-2">
        <div class="flex items-center justify-between py-3">
          <div>
            <div class="text-sm font-medium">允许局域网设备连接 (allow-lan)</div>
            <div class="text-xs text-muted-foreground">开启后同局域网的电脑、手机或其他 Docker 容器均可使用代理</div>
          </div>
          <Switch v-model="form.allowLan" />
        </div>
        <div class="flex items-center justify-between py-3">
          <div>
            <div class="text-sm font-medium">启用 TUN 模式（透明网关）</div>
            <div class="text-xs text-muted-foreground">需在 docker-compose 中启用 cap_add: NET_ADMIN 并挂载 /dev/net/tun</div>
          </div>
          <Switch v-model="form.tunEnable" />
        </div>
        <div class="flex items-center justify-between py-3">
          <div>
            <div class="text-sm font-medium">启用 Fake-IP DNS</div>
            <div class="text-xs text-muted-foreground">降低 DNS 解析延迟并提升分流准确性</div>
          </div>
          <Switch v-model="form.fakeIp" />
        </div>
        <div class="flex items-center justify-between py-3">
          <div>
            <div class="text-sm font-medium">TCP 并发连接 (tcp-concurrent)</div>
            <div class="text-xs text-muted-foreground">多 IP 并发握手以加快连接建立</div>
          </div>
          <Switch v-model="form.tcpConcurrent" />
        </div>
        <div class="flex items-center justify-between py-3">
          <div>
            <div class="text-sm font-medium">启用 IPv6</div>
            <div class="text-xs text-muted-foreground">无 IPv6 代理环境建议关闭以减少连接超时</div>
          </div>
          <Switch v-model="form.ipv6" />
        </div>
      </div>
    </Card>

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
          <span class="font-mono text-sm font-semibold">Clash One {{ props.status?.appVersion || 'v1.5.1' }}</span>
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
    <Card class="p-5 space-y-3">
      <div class="flex items-center justify-between">
        <div>
          <h2 class="font-semibold text-base">其他 Docker 容器代理环境变量</h2>
          <p class="text-xs text-muted-foreground mt-0.5">可直接复制到其他容器的环境变量中走本服务代理</p>
        </div>
        <Button variant="outline" size="sm" @click="copyEnv">
          <Copy class="h-3.5 w-3.5" />
          一键复制
        </Button>
      </div>
      <pre class="rounded-lg border border-border bg-muted/40 p-3 text-xs font-mono overflow-x-auto">{{ proxyEnvSnippet }}</pre>
    </Card>
  </div>
</template>
