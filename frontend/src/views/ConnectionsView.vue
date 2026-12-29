<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { toast } from '@/lib/toast'
import { Trash2, X } from 'lucide-vue-next'
import SearchField from '@/components/ui/SearchField.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { api } from '@/lib/api'
import { formatBytes } from '@/lib/utils'

import LevelSelect from '@/components/LevelSelect.vue'
import { snapshot, downloadTotal, uploadTotal, startConnections, clearClosed, connectionStatus, logStatus } from '@/lib/live'

const closed = ref(false)
const search = ref('')
const level = ref('all')
const network = ref('all')
const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  const rows = closed.value ? snapshot.value.closed : snapshot.value.active
  return rows.filter(c => {
    const m = c.metadata
    if (network.value !== 'all' && m.network.toLowerCase() !== network.value) return false
    if (level.value !== 'all' && !c.levels?.includes(level.value)) return false
    return !q || [m.host, m.destinationIP, m.destinationPort, m.sourceIP, m.process,
      c.rule, c.rulePayload, ...(c.chains || [])].join(' ').toLowerCase().includes(q)
  })
})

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

onMounted(startConnections)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">连接</h1>
        <p class="text-sm text-muted-foreground tabular-nums mt-0.5">
          {{ connectionStatus }} · 匹配 {{ filtered.length }} 条 · 累计上传 {{ formatBytes(uploadTotal) }} · 累计下载 {{ formatBytes(downloadTotal) }}
        </p>
      </div>
      <div class="flex items-center gap-2 max-md:w-full">
        <SearchField v-model="search" class="max-md:min-w-0 max-md:flex-1" placeholder="主机 / 来源 / 进程 / 规则" wide />
        <Button v-if="closed" size="sm" variant="outline" :disabled="!snapshot.closed.length" @click="clearClosed">清空记录</Button>
        <Button v-else variant="destructive" size="sm" :disabled="!snapshot.active.length" @click="closeAll">
          <Trash2 class="h-3.5 w-3.5" />
          断开全部
        </Button>
      </div>
    </div>

    <div class="space-y-2">
      <div class="flex flex-wrap gap-2 items-center">
        <div class="inline-flex rounded-lg bg-muted p-1">
          <Button size="sm" :variant="closed ? 'ghost' : 'default'" :aria-pressed="!closed" @click="closed = false">活跃 {{ snapshot.active.length }}</Button>
          <Button size="sm" :variant="closed ? 'default' : 'ghost'" :aria-pressed="closed" @click="closed = true">已关闭 {{ snapshot.closed.length }}</Button>
        </div>
        <LevelSelect v-model="level" />
        <select v-model="network" aria-label="网络协议" class="h-8 max-md:h-10 rounded-lg border border-input bg-background px-2 text-xs">
          <option value="all">全部协议</option>
          <option value="tcp">TCP</option>
          <option value="udp">UDP</option>
        </select>
      </div>
      <p class="text-xs text-muted-foreground">
        <span v-if="closed">保留本次页面会话中观察到的最近 500 条关闭记录，时间为检测到关闭的时间。</span>
        <span v-else>日志{{ logStatus }} · 级别按近期日志关联，未匹配的连接仅在 ALL 中显示。</span>
      </p>
    </div>
    <Card class="overflow-hidden max-md:rounded-none max-md:border-0 max-md:bg-transparent max-md:shadow-none">
      <div class="md:max-h-[70vh] md:overflow-auto">
        <table class="max-md:block w-full text-left text-xs">
          <thead class="max-md:sr-only sticky top-0 z-10 border-b border-border bg-muted/90 backdrop-blur-xs text-muted-foreground">
            <tr>
              <th class="px-4 py-2.5 font-medium">目标主机</th>
              <th class="px-4 py-2.5 font-medium">协议 / 日志级别</th>
              <th class="px-4 py-2.5 font-medium">命中规则</th>
              <th class="px-4 py-2.5 font-medium">代理链路</th>
              <th class="px-4 py-2.5 font-medium text-right">下载 / 上传</th>
              <th class="px-3 py-2.5 font-medium text-right">{{ closed ? '关闭时间' : '下载 / 上传速度' }}</th>
              <th v-if="!closed" class="px-3 py-2.5 w-10"></th>
            </tr>
          </thead>
          <tbody class="max-md:grid max-md:gap-2.5 md:divide-y divide-border">
            <tr v-if="filtered.length === 0">
              <td :colspan="closed ? 6 : 7" class="px-4 py-10 text-center text-muted-foreground">{{ search || network !== 'all' || level !== 'all' ? '没有匹配的连接' : closed ? '暂无已关闭连接' : '暂无活跃连接' }}</td>
            </tr>
            <tr v-for="c in filtered" :key="c.id" class="connection md:hover:bg-muted/30 transition-colors">
              <td class="px-4 py-2.5 font-mono max-w-[260px] truncate" :title="c.metadata?.host || c.metadata?.destinationIP">
                {{ c.metadata?.host || c.metadata?.destinationIP }}:{{ c.metadata?.destinationPort }}
                <div class="text-muted-foreground text-[11px] truncate">{{ c.metadata.process || c.metadata.sourceIP }}</div>
              </td>
              <td class="px-4 py-2.5">
                <Badge variant="secondary">{{ c.metadata?.network?.toUpperCase() }}</Badge>
                <div class="mt-1 text-[10px] uppercase text-muted-foreground">{{ c.levels?.join(' · ') || '—' }}</div>
              </td>
              <td class="px-4 py-2.5 max-w-[180px] truncate text-muted-foreground" :title="c.rule + (c.rulePayload ? `(${c.rulePayload})` : '')">
                <span class="md:hidden">规则 · </span>{{ c.rule }}{{ c.rulePayload ? `(${c.rulePayload})` : '' }}
              </td>
              <td class="px-4 py-2.5 max-w-[200px] truncate" :title="(c.chains || []).slice().reverse().join(' → ')">
                <span class="md:hidden">链路 · </span>{{ (c.chains || []).slice().reverse().join(' → ') }}
              </td>
              <td class="px-4 py-2.5 text-right font-mono tabular-nums whitespace-nowrap">
                <span class="md:hidden">↓ </span>{{ formatBytes(c.download) }} <span class="hidden md:inline">/</span><span class="md:hidden">　↑ </span>{{ formatBytes(c.upload) }}
              </td>
              <td class="px-3 py-2.5 text-right font-mono tabular-nums whitespace-nowrap">
                <span v-if="c.closedAt"><span class="md:hidden">关闭于 </span>{{ new Date(c.closedAt).toLocaleTimeString('zh-CN') }}</span>
                <span v-else>↓ {{ formatBytes(c.downRate) }}/s　↑ {{ formatBytes(c.upRate) }}/s</span>
              </td>
              <td v-if="!closed" class="px-3 py-2.5 text-right">
                <button
                  type="button"
                  :aria-label="'断开连接 ' + (c.metadata?.host || c.metadata?.destinationIP)"
                  @click="closeOne(c.id)"
                  class="max-md:grid max-md:size-10 max-md:place-items-center rounded p-1 text-muted-foreground hover:bg-destructive/10 hover:text-destructive cursor-pointer"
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
<style scoped>
@media (width < 48rem) {
  .connection {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: .5rem;
    align-items: center;
    padding: .875rem;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--card);
  }
  .connection td {
    padding: 0;
    max-width: none;
    white-space: normal;
    overflow-wrap: anywhere;
    text-align: left;
  }
  .connection td:first-child { font-size: .875rem; font-weight: 600; }
  .connection td:nth-child(5) { grid-column: span 2; }
  .connection td:nth-child(3), .connection td:nth-child(4) { grid-column: span 2; }
  .connection td:nth-child(6) { min-width: 0; }
  .connection td:nth-child(7) { justify-self: end; margin: -.25rem; }
}
</style>
