<script setup lang="ts">
import { ref } from 'vue'
import { api, type ProxyDirectory, type Settings } from '@/lib/api'
import { toast } from '@/lib/toast'
import Switch from './ui/Switch.vue'
import Dialog from './ui/Dialog.vue'
import Button from './ui/Button.vue'
import ProxyEditor from './ProxyEditor.vue'

const props = defineProps<{ saved: Settings; disabled: boolean }>()
const emit = defineEmits<{ changed: [firstActivation?: boolean] }>()
const directory = ref<ProxyDirectory>()
const busy = ref(false)

async function toggle() {
  if (busy.value || props.disabled) return
  busy.value = true
  try {
    const current = await api.proxyUsers()
    if (current.enabled !== !!props.saved.proxyAuthEnabled) emit('changed')
    else if (!current.enabled && current.saved && !current.broken && !current.legacy) {
      const result = await api.changeUsers(current.revision, { action: 'enable' })
      toast.success('已恢复代理用户认证')
      changed(result.firstActivation)
    } else directory.value = current
  } catch (e: any) { toast.error(e.message) }
  finally { busy.value = false }
}

function changed(firstActivation = false) {
  directory.value = undefined
  emit('changed', firstActivation)
}

async function disable() {
  if (!directory.value || busy.value) return
  busy.value = true
  try {
    await api.changeUsers(directory.value.revision, { action: 'disable' })
    toast.success('已关闭认证，代理用户已保留')
    changed()
  } catch (e: any) { toast.error(e.message) }
  finally { busy.value = false }
}
</script>

<template>
  <div :data-tour="saved.proxyAuthEnabled ? 'users' : saved.legacyProxyAuth ? 'legacy' : undefined"
    class="flex items-center justify-between gap-4 rounded-lg border border-border p-3">
    <div>
      <div class="text-sm font-medium">代理用户认证</div>
      <p class="mt-1 text-xs text-muted-foreground">
        {{ saved.legacyProxyAuth ? '认证由当前配置文件管理，开启后可由面板接管。' :
          saved.proxyAuthEnabled ? '在「代理用户」中管理 HTTP 和 SOCKS5 账号、连接配置与流量。' :
          '开启后，HTTP 和 SOCKS5 客户端需要使用代理账号连接。' }}
      </p>
      <p v-if="disabled" class="mt-1 text-xs text-muted-foreground">请先保存其他设置并等待操作完成。</p>
    </div>
    <Switch :model-value="!!saved.proxyAuthEnabled" :disabled="disabled || busy" aria-label="代理用户认证" @update:model-value="toggle" />
  </div>
  <ProxyEditor v-if="directory && !directory.enabled" :directory="directory" action="enable" @close="directory = undefined" @saved="changed" />
  <Dialog v-if="directory?.enabled" :open="true" title="关闭代理用户认证？" class="max-w-md" @update:open="directory = undefined">
    <p class="text-sm">关闭后，所有能连接代理端口的客户端均可免密使用代理。「代理用户」将隐藏，已建账号和服务器地址会保留。</p>
    <div class="mt-5 flex justify-end gap-2">
      <Button variant="outline" @click="directory = undefined">取消</Button>
      <Button variant="destructive" :disabled="busy" @click="disable">关闭认证</Button>
    </div>
  </Dialog>
</template>
