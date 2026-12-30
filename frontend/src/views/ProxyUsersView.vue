<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Pencil, Plus, RefreshCw, Trash2, Server } from 'lucide-vue-next'
import { api, type ProxyDirectory, type ProxyUser } from '@/lib/api'
import { isLanIPv4 } from '@/lib/proxyEnv'
import { formatBytes } from '@/lib/utils'
import { toast } from '@/lib/toast'
import ProxyGuide from '@/components/ProxyGuide.vue'
import ProxyEditor from '@/components/ProxyEditor.vue'
import ProxyDetails from '@/components/ProxyDetails.vue'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Switch from '@/components/ui/Switch.vue'
import Dialog from '@/components/ui/Dialog.vue'

const props = defineProps<{ guide?: boolean }>()
const emit = defineEmits<{ changed: []; finish: []; back: [] }>()
const guideStep = ref<2 | 3>(2)
const directory = ref<ProxyDirectory>()
const guideUser = computed(() => props.guide ? directory.value?.users.find(user => user.enabled) : undefined)
const error = ref('')
const busy = ref(false)
const modal = ref<'address' | 'create' | 'edit' | 'details' | 'delete'>()
const selected = ref<ProxyUser>()
const detected = isLanIPv4(window.location.hostname) ? window.location.hostname : ''
const suggestion = ref('')
const ignoreKey = computed(() => 'proxy-host-ignore:' + directory.value?.ip + ':' + detected)
const ignored = ref(false)
const mismatch = computed(() => directory.value?.confirmed && detected && detected !== directory.value.ip && !ignored.value)
const days = computed(() => Math.min(7, directory.value?.traffic.retentionDays ?? 7))
let timer: number

function close() {
  modal.value = undefined
  selected.value = undefined
  suggestion.value = ''
}
async function load() {
  if (busy.value || modal.value) return
  busy.value = true
  try {
    const result = await api.proxyUsers()
    if (!result.enabled) { directory.value = undefined; emit('finish'); emit('changed'); return }
    directory.value = result
    if (props.guide && !guideUser.value) emit('finish')
    ignored.value = localStorage.getItem(ignoreKey.value) === 'yes'
    error.value = ''
  } catch (e: any) { error.value = e.message; emit('finish') }
  finally { busy.value = false }
}
function keep() {
  ignored.value = true
  localStorage.setItem(ignoreKey.value, 'yes')
}
function saved() {
  close()
  emit('changed')
  void load()
}
async function openUser(id: string, action: 'edit' | 'details') {
  if (busy.value) return
  busy.value = true
  try {
    selected.value = await api.proxyUser(id)
    modal.value = action
  } catch (e: any) { toast.error(e.message); emit('finish') }
  finally { busy.value = false }
}
async function change(user: ProxyUser, action: 'delete' | 'toggle') {
  if (!directory.value || busy.value) return
  busy.value = true
  try {
    await api.changeUsers(directory.value.revision, { action, user: { id: user.id, enabled: !user.enabled } })
    toast.success(action === 'delete' ? '已删除用户' : user.enabled ? '已停用用户' : '已启用用户')
    close()
    emit('changed')
  } catch (e: any) { toast.error(e.message); close() }
  finally { busy.value = false; void load() }
}
onMounted(() => {
  void load()
  timer = window.setInterval(() => { if (!document.hidden && !props.guide) void load() }, 15000)
})
onUnmounted(() => window.clearInterval(timer))
</script>

<template>
  <div class="space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <h1 class="text-2xl font-bold tracking-tight">代理用户</h1>
      <div class="flex gap-2">
        <Button variant="outline" size="icon" :disabled="busy" aria-label="刷新用户" @click="load"><RefreshCw class="size-4" :class="{ 'animate-spin': busy }" /></Button>
        <Button v-if="directory" size="sm" :disabled="busy" @click="modal = 'create'"><Plus class="size-4" />添加用户</Button>
      </div>
    </header>
    <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
    <template v-if="directory">
      <Card class="space-y-3 p-4" data-guide-target="2">
        <div class="flex flex-wrap items-center gap-3">
          <Server class="size-5 text-primary" />
          <h2 class="text-sm font-medium">代理服务器</h2>
          <code class="mr-auto text-sm">{{ directory.ip ? directory.ip + ':' + (directory.port || directory.mixedPort) : '待设置' }}</code>
          <Button variant="outline" size="sm" :disabled="busy || guide" @click="modal = 'address'"><Pencil class="size-3.5" />{{ directory.confirmed ? '修改地址' : '确认地址' }}</Button>
        </div>
        <p v-if="!directory.confirmed" class="text-xs text-muted-foreground">原有账号仍可使用。请确认 NAS 地址和端口后再复制连接配置。</p>
        <div v-if="mismatch && !guide" class="flex flex-wrap items-center gap-2 text-sm">
          <span class="mr-auto">当前访问地址为 {{ detected }}，是否更新代理服务器地址？</span>
          <Button size="sm" variant="ghost" @click="keep">保持原地址</Button>
          <Button size="sm" variant="outline" :disabled="busy" @click="suggestion = detected; modal = 'address'">更新地址</Button>
        </div>
        <p v-if="!directory.allowLan" class="text-sm text-amber-600">局域网访问未开启，请在「设置」中允许局域网设备连接。</p>
        <p v-if="directory.broken" class="text-sm text-destructive">凭据不可用，代理已暂停。请恢复原凭据文件，或添加新用户重设认证。</p>
      </Card>
      <Card class="overflow-hidden">
        <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-sm">
          <h2 class="font-medium">用户列表 · {{ directory.users.length }}</h2>
          <span class="text-xs text-muted-foreground">{{ directory.traffic.enabled ? '点击用户名查看连接配置和流量统计' : '流量统计已暂停' }}</span>
        </div>
        <div class="overflow-x-auto">
          <table class="w-full whitespace-nowrap text-left text-sm tabular-nums">
            <thead class="bg-muted/50 text-xs text-muted-foreground"><tr>
              <th>用户名 / 备注</th><th>活跃连接</th><th>今日流量</th><th v-if="days > 1">近 {{ days }} 天</th><th>启用</th><th>操作</th>
            </tr></thead>
            <tbody>
              <tr v-for="u in directory.users" :key="u.id" class="border-t border-border hover:bg-muted/30">
                <td><button :data-guide-target="u.id === guideUser?.id ? 3 : undefined"
                    :aria-describedby="u.id === guideUser?.id && guideStep === 3 ? 'proxy-guide' : undefined"
                    class="block min-h-8 max-w-56 truncate text-left font-medium text-primary hover:underline" :disabled="busy" @click="openUser(u.id, 'details')">{{ u.username }}</button>
                  <p v-if="u.note" class="mt-1 max-w-56 truncate text-xs text-muted-foreground">{{ u.note }}</p></td>
                <td>{{ u.active }}</td><td>{{ formatBytes(u.today) }}</td><td v-if="days > 1">{{ formatBytes(u.recent) }}</td>
                <td><Switch :model-value="u.enabled" :disabled="busy" :aria-label="'启用 ' + u.username" @update:model-value="change(u, 'toggle')" /></td>
                <td><div class="flex gap-1">
                  <Button variant="ghost" size="icon" :aria-label="'编辑 ' + u.username" title="编辑用户与密码" :disabled="busy" @click="openUser(u.id, 'edit')"><Pencil class="size-4" /></Button>
                  <Button variant="ghost" size="icon" :aria-label="'删除 ' + u.username" title="删除用户" :disabled="busy" @click="selected = u; modal = 'delete'"><Trash2 class="size-4 text-destructive" /></Button>
                </div></td>
              </tr>
            </tbody>
          </table>
        </div>
      </Card>
      <ProxyGuide v-if="guideUser && !modal" :key="guideStep" :step="guideStep"
        @next="guideStep = 3" @back="guideStep === 2 ? emit('back') : guideStep = 2" />
      <ProxyDetails v-if="modal === 'details' && selected" :directory="directory" :user="selected" :guide="!!guideUser"
        @finish="close(); emit('finish')" @close="close" />
      <Dialog v-else-if="modal === 'delete' && selected" :open="true" class="max-w-sm" title="删除代理用户？" @update:open="close">
        <p class="break-all text-sm">删除后，{{ selected.username }} 将无法再建立新的代理连接，重建同名账号不会继承历史流量。</p>
        <div class="mt-4 flex justify-end gap-2">
          <Button variant="outline" @click="close">取消</Button>
          <Button variant="destructive" :disabled="busy" @click="change(selected, 'delete')">确认删除</Button>
        </div>
      </Dialog>
      <ProxyEditor v-else-if="modal === 'address' || modal === 'create' || modal === 'edit'" :action="modal" :directory="directory"
        :user="selected" :suggestion="suggestion" @close="close" @saved="saved" />
    </template>
  </div>
</template>

<style scoped>
td, th { padding: 12px 16px }
th { font-weight: 500 }
</style>
