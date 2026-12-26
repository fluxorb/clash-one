<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { toast } from '@/lib/toast'
import { Search, Trash2, X } from 'lucide-vue-next'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { api, wsUrl } from '@/lib/api'
import { formatBytes } from '@/lib/utils'

const connections = ref<any[]>([])
const downloadTotal = ref(0)
const uploadTotal = ref(0)
const search = ref('')
let ws: WebSocket | null = null

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return connections.value
  return connections.value.filter((c) => {
    const host = (c.metadata?.host || c.metadata?.destinationIP || '').toLowerCase()
    const chain = (c.chains || []).join(' ').toLowerCase()
    const rule = (c.rule || '').toLowerCase()
    return host.includes(q) || chain.includes(q) || rule.includes(q)
  })
})

function connect() {
  ws = new WebSocket(wsUrl('/api/mihomo/connections'))
  ws.onmessage = (ev) => {
    try {
      const data = JSON.parse(ev.data)
      connections.value = data.connections || []
      downloadTotal.value = data.downloadTotal || 0
      uploadTotal.value = data.uploadTotal || 0
    } catch {}
  }
}

async function closeOne(id: string) {
  try {
    await api.closeConnection(id)
  } catch (e: any) {
    toast.error('断开连接失败', { description: e.message })
  }
}

async function closeAll() {
  try {
    await api.closeAllConnections()
    toast.success('已断开全部活跃连接')
  } catch (e: any) {
    toast.error('操作失败', { description: e.message })
  }
}

onMounted(connect)
onUnmounted(() => ws?.close())
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">活跃连接</h1>
        <p class="text-sm text-muted-foreground mt-0.5">
          共 {{ connections.length }} 条连接 · 累计上传 {{ formatBytes(uploadTotal) }} · 累计下载 {{ formatBytes(downloadTotal) }}
        </p>
      </div>
      <div class="flex items-center gap-2">
        <div class="relative">
          <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          <input
            v-model="search"
            type="text"
            placeholder="过滤域名 / 链路 / 规则..."
            class="h-8 w-56 rounded-lg border border-input bg-background pl-8 pr-7 text-xs focus:outline-none focus:ring-2 focus:ring-ring"
          />
          <button v-if="search" type="button" aria-label="清空搜索" @click="search = ''"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground cursor-pointer">
            <X class="h-3.5 w-3.5" />
          </button>
        </div>
        <Button variant="destructive" size="sm" :disabled="connections.length === 0" @click="closeAll">
          <Trash2 class="h-3.5 w-3.5" />
          断开全部
        </Button>
      </div>
    </div>

    <Card class="overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full text-left text-xs">
          <thead class="border-b border-border bg-muted/40 text-muted-foreground">
            <tr>
              <th class="px-4 py-2.5 font-medium">目标主机</th>
              <th class="px-4 py-2.5 font-medium">类型</th>
              <th class="px-4 py-2.5 font-medium">命中规则</th>
              <th class="px-4 py-2.5 font-medium">代理链路</th>
              <th class="px-4 py-2.5 font-medium text-right">下载 / 上传</th>
              <th class="px-3 py-2.5 w-10"></th>
            </tr>
          </thead>
          <tbody class="divide-y divide-border">
            <tr v-if="filtered.length === 0">
              <td colspan="6" class="px-4 py-10 text-center text-muted-foreground">暂无活跃连接</td>
            </tr>
            <tr v-for="c in filtered" :key="c.id" class="hover:bg-muted/30 transition-colors">
              <td class="px-4 py-2.5 font-mono max-w-[260px] truncate" :title="c.metadata?.host || c.metadata?.destinationIP">
                {{ c.metadata?.host || c.metadata?.destinationIP }}:{{ c.metadata?.destinationPort }}
              </td>
              <td class="px-4 py-2.5">
                <Badge variant="secondary">{{ c.metadata?.network?.toUpperCase() }}</Badge>
              </td>
              <td class="px-4 py-2.5 max-w-[180px] truncate text-muted-foreground">
                {{ c.rule }}{{ c.rulePayload ? `(${c.rulePayload})` : '' }}
              </td>
              <td class="px-4 py-2.5 max-w-[200px] truncate">
                {{ (c.chains || []).slice().reverse().join(' → ') }}
              </td>
              <td class="px-4 py-2.5 text-right font-mono tabular-nums whitespace-nowrap">
                {{ formatBytes(c.download) }} / {{ formatBytes(c.upload) }}
              </td>
              <td class="px-3 py-2.5 text-right">
                <button
                  type="button"
                  @click="closeOne(c.id)"
                  class="rounded p-1 text-muted-foreground hover:bg-destructive/10 hover:text-destructive cursor-pointer"
                >
                  <X class="h-3.5 w-3.5" />
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </Card>
  </div>
</template>
