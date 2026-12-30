<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ChartNoAxesColumn } from 'lucide-vue-next'
import { api, type TrafficSettings } from '@/lib/api'
import { toast } from '@/lib/toast'
import { formatBytes } from '@/lib/utils'
import Card from '@/components/ui/Card.vue'
import Switch from '@/components/ui/Switch.vue'
import Button from '@/components/ui/Button.vue'
import Dialog from '@/components/ui/Dialog.vue'

const current = ref<TrafficSettings>()
const busy = ref(false)
const confirmOpen = ref(false)
const shorter = ref(0)

async function update(request: () => Promise<TrafficSettings>, message?: string) {
  if (busy.value) return
  busy.value = true
  try {
    current.value = await request()
    if (message) toast.success(message)
    confirmOpen.value = false
  } catch (error) {
    toast.error(error instanceof Error ? error.message : '统计设置请求失败')
  } finally {
    busy.value = false
  }
}

function save(enabled: boolean, days: number) {
  update(() => api.saveTraffic(enabled, days), '统计设置已保存')
}
function changeDays(event: Event) {
  const select = event.target as HTMLSelectElement
  const days = Number(select.value)
  const before = current.value!
  select.value = String(before.retentionDays)
  if (days < before.retentionDays) {
    shorter.value = days
    confirmOpen.value = true
  } else save(before.enabled, days)
}
onMounted(() => update(api.trafficSettings))
</script>

<template>
  <Card class="space-y-4 p-5">
    <div class="flex items-center justify-between gap-2">
      <h2 class="flex items-center gap-2 font-semibold">
        <ChartNoAxesColumn class="size-4 text-muted-foreground" />流量统计
      </h2>
      <Switch v-if="current" aria-label="流量统计" :disabled="busy" :model-value="current.enabled"
        @update:model-value="save($event, current.retentionDays)" />
      <Button v-else variant="outline" size="sm" :disabled="busy" @click="update(api.trafficSettings)">{{ busy ? '读取中' : '重试' }}</Button>
    </div>
    <template v-if="current">
      <p class="text-xs text-muted-foreground">按代理用户、来源 IP 和访问目标汇总流量。关闭后停止采集，已有记录按保留时间清理。</p>
      <div class="flex items-center justify-between gap-2 text-sm">
        <label for="traffic-days">保留时间</label>
        <select id="traffic-days" :value="current.retentionDays" :disabled="busy" @change="changeDays"
          class="h-9 rounded-lg border border-input bg-background px-3 text-sm">
          <option v-for="days in [1, 3, 7, 30]" :key="days" :value="days">{{ days }} 天</option>
        </select>
      </div>
      <div class="flex items-center justify-between gap-2 border-t border-border pt-3">
        <span v-if="current.persistent" class="text-xs text-muted-foreground">数据库占用 {{ formatBytes(current.bytes) }}</span>
        <span v-else class="text-xs text-amber-600">统计数据库不可用，暂时无法持久保存</span>
        <Button size="sm" variant="outline" :disabled="busy || !current.persistent" @click="shorter = 0; confirmOpen = true">清空统计</Button>
      </div>
    </template>
    <Dialog v-model:open="confirmOpen" class="max-w-sm" :title="shorter ? '缩短保留时间' : '清空流量统计'">
      <p class="text-sm">{{ shorter ? '仅保留最近 ' + shorter + ' 个自然日的统计，更早的记录将被删除。' : '将删除全部历史流量统计。' }}此操作无法撤销。</p>
      <div v-if="current" class="mt-5 flex justify-end gap-2">
        <Button variant="outline" :disabled="busy" @click="confirmOpen = false">取消</Button>
        <Button variant="destructive" :disabled="busy" @click="shorter ? save(current.enabled, shorter) : update(api.clearTraffic, '统计已清空')">确认</Button>
      </div>
    </Dialog>
  </Card>
</template>
