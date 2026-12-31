<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, type ProxyDirectory, type Settings } from '@/lib/api'
import { guestVariables } from '@/lib/proxyEnv'
import { toast } from '@/lib/toast'
import ProxyFields from './ProxyFields.vue'
import ProxyEditor from './ProxyEditor.vue'
import Card from './ui/Card.vue'
import Button from './ui/Button.vue'

const props = defineProps<{ saved: Settings; disabled: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const directory = ref<ProxyDirectory>()
const loading = ref(false)
const rows = computed(() => guestVariables(props.saved, window.location.hostname))

async function edit() {
  loading.value = true
  try {
    const current = await api.proxyUsers()
    if (current.enabled || current.legacy) emit('changed')
    else directory.value = current
  } catch (e: any) { toast.error(e.message) }
  finally { loading.value = false }
}
</script>

<template>
  <Card data-tour="docker" class="scroll-mb-5 space-y-3 p-5">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">其他 Docker 容器代理环境变量</h2>
      <Button v-if="saved.allowLan" size="sm" variant="outline" :disabled="disabled || loading" @click="edit">
        {{ rows ? '修改地址' : '设置地址' }}
      </Button>
    </div>
    <p v-if="!saved.allowLan" class="text-sm text-muted-foreground">请先在「代理与网络」开启允许局域网设备连接并保存。</p>
    <template v-else-if="rows">
      <p class="text-xs leading-5 text-muted-foreground">在目标容器的环境变量中逐条添加，分别复制左侧变量名和右侧变量值。请核对 NAS 地址和映射端口。</p>
      <ProxyFields :rows="rows" copy-names />
    </template>
    <p v-else class="text-sm text-muted-foreground">未识别到局域网地址，请点击「设置地址」填写宿主机 IP。</p>
    <ProxyEditor v-if="directory" :directory="directory" action="address" @close="directory = undefined"
      @saved="directory = undefined; emit('changed')" />
  </Card>
</template>
