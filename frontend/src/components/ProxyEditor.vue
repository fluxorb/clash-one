<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { RefreshCw } from 'lucide-vue-next'
import { api, type ProxyDirectory, type ProxyUser } from '@/lib/api'
import { isLanIPv4, proxyHost } from '@/lib/proxyEnv'
import { toast } from '@/lib/toast'
import Dialog from './ui/Dialog.vue'
import Button from './ui/Button.vue'
import Switch from './ui/Switch.vue'

const props = defineProps<{
  directory: ProxyDirectory
  action: 'enable' | 'address' | 'create' | 'edit'
  user?: ProxyUser
}>()
const emit = defineEmits<{ close: []; saved: [firstActivation: boolean] }>()
const { directory: dir, action } = props
const address = action === 'address'
const account = !address && (action !== 'enable' || !dir.saved)
const detected = proxyHost(dir.ip, dir.confirmed, window.location.hostname)
const ip = ref(detected || dir.ip || '')
const port = ref(dir.port || dir.mixedPort)
const customPort = ref(!!dir.port)
const draft = reactive<ProxyUser>({
  id: props.user?.id ?? '', username: props.user?.username ?? (dir.saved ? '' : 'clash'),
  password: props.user?.password ?? '', note: props.user?.note ?? '', enabled: props.user?.enabled ?? true,
})
const title = { enable: '开启代理用户认证', address: '代理服务器地址', create: '添加代理用户', edit: '编辑代理用户' }[action]
const validIP = computed(() => isLanIPv4(ip.value))
const takeover = ref(false)
const saving = ref(false)
const generating = ref(false)
const error = ref('')

async function generate() {
  if (generating.value) return
  generating.value = true
  try {
    draft.password = (await api.newProxyPassword()).password
    error.value = ''
  } catch { error.value = '密码生成失败，请重试或手动填写' }
  finally { generating.value = false }
}
onMounted(() => { if (account && !props.user) void generate() })

async function save() {
  if (saving.value || generating.value) return
  if (address && !validIP.value) return error.value = '请填写 NAS 的局域网 IPv4 地址'
  if (address && customPort.value && (!Number.isInteger(port.value) || port.value < 1 || port.value > 65535)) return error.value = '端口应为 1 至 65535 的整数'
  if (account && !/^[a-zA-Z0-9._-]{1,64}$/.test(draft.username)) return error.value = '用户名须为 1 至 64 位字母、数字、点、下划线或短横线'
  if (account && !/^[!-9;-~]{10,128}$/.test(draft.password || '')) return error.value = '密码须为 10 至 128 位可打印 ASCII 字符，不含冒号或空格'
  if (dir.legacy && !takeover.value) return error.value = '请确认接管原配置的认证'
  saving.value = true
  try {
    const result = await api.changeUsers(dir.revision, {
      action, takeover: takeover.value,
      ...(address && { ip: ip.value, customPort: customPort.value, port: customPort.value ? port.value : undefined }),
      user: account ? draft : undefined,
    })
    if (!result.firstActivation) toast.success(action === 'enable' ? '已开启代理用户认证' : '代理设置已保存')
    emit('saved', result.firstActivation)
  } catch (e: any) { error.value = e.message }
  finally { saving.value = false }
}
</script>

<template>
  <Dialog :open="true" :title="title" class="max-w-lg" @update:open="emit('close')">
    <form class="space-y-4 text-sm" @submit.prevent="save">
      <fieldset v-if="address" class="space-y-2" :disabled="saving">
        <label>宿主机 IP<input v-model.trim="ip" placeholder="NAS 局域网 IPv4" autocomplete="off" inputmode="decimal" /></label>
        <p v-if="!ip || (detected && ip === detected && !dir.confirmed)" class="text-xs text-muted-foreground">
          {{ ip ? '当前使用自动识别的地址，保存后将固定使用此 IP。' : '请输入宿主机的局域网 IPv4 地址。' }}
        </p>
        <p v-if="!customPort" class="pt-2">代理端口：{{ dir.mixedPort }} <span class="text-xs text-muted-foreground">（跟随混合端口）</span></p>
        <label class="flex cursor-pointer items-center gap-2 py-1">
          <input v-model="customPort" type="checkbox" class="size-4 accent-primary" @change="error = ''" />
          自定义 Docker 映射端口
        </label>
        <template v-if="customPort">
          <label>宿主机映射端口<input v-model.number="port" type="number" min="1" max="65535" required /></label>
          <p class="text-xs text-muted-foreground">例如 Docker 映射为 17890:7890 时，填写 17890。此处只影响连接参数，不修改 Docker 映射。</p>
        </template>
        <p v-if="!dir.allowLan" class="text-xs text-amber-600">当前未允许局域网连接，请在设置中开启后再从其他容器访问。</p>
      </fieldset>
      <p v-if="dir.broken" class="text-destructive">原凭据不可用。请先检查配置备份，创建新账号会替换原凭据。</p>
      <fieldset v-if="account" class="space-y-3" :disabled="saving">
        <legend v-if="action === 'enable'" class="mb-2 font-medium">首个代理用户</legend>
        <p v-if="action === 'enable'" class="text-xs text-muted-foreground">可直接使用默认用户名和随机生成的 10 位密码，也可以自行修改。</p>
        <label>用户名<input v-model.trim="draft.username" maxlength="64" autocomplete="off" placeholder="例如 moviepilot" /></label>
        <div>
          <div class="flex items-center justify-between">
            <label for="proxy-password">密码</label>
            <button type="button" class="inline-flex items-center gap-1 text-xs text-primary" :disabled="generating" @click="generate">
              <RefreshCw class="size-3" :class="{ 'animate-spin': generating }" />随机生成
            </button>
          </div>
          <input id="proxy-password" v-model="draft.password" :disabled="generating" autocomplete="off" spellcheck="false" maxlength="128" placeholder="至少 10 位" />
        </div>
        <label>备注<input v-model.trim="draft.note" maxlength="80" placeholder="选填，例如影视管理" /></label>
        <div v-if="action !== 'enable'" class="flex items-center justify-between">启用用户<Switch v-model="draft.enabled" aria-label="启用用户" /></div>
      </fieldset>
      <p v-else-if="action === 'enable'">将恢复已保存的 {{ dir.saved }} 个代理用户，保留各用户的启停状态。</p>
      <label v-if="dir.legacy" class="flex gap-2"><input v-model="takeover" type="checkbox" />确认由面板接管认证，原配置中的认证和免验证网段将不再生效。</label>
      <p v-if="error" role="alert" class="text-destructive">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" :disabled="saving" @click="emit('close')">取消</Button>
        <Button type="submit" :disabled="saving || generating">{{ action === 'enable' ? '确认并开启' : '确认并保存' }}</Button>
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
label:not(.flex) { display: block }
input:not([type=checkbox]) { display:block; margin-top:6px; width:100%; height:36px; padding:0 10px; border:1px solid var(--input); background:var(--background); border-radius:8px }
input:focus { outline:2px solid var(--ring) }
</style>
