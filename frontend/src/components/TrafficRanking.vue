<script setup lang="ts">
import { ref, watch } from 'vue'
import { ChevronLeft, ChevronRight, RefreshCw } from 'lucide-vue-next'
import { useTrafficPage } from '@/lib/useTrafficPage'
import { api } from '@/lib/api'
import { formatBytes } from '@/lib/utils'
import Button from '@/components/ui/Button.vue'
import TrafficDetail from './TrafficDetail.vue'
import Card from '@/components/ui/Card.vue'

const selected = ref('')
const dimensions = [
  { id: 'source', name: '来源 IP' },
  { id: 'domain', name: '访问域名' },
  { id: 'destination', name: '目标 IP' },
]
const by = ref('source')
const period = ref('today')
const days = ref(7)
const { data: result, failed, loading, load } = useTrafficPage(period, by, page => api.ranking(by.value, period.value, page))
watch(result, value => { if (value) days.value = value.retentionDays })
</script>

<template>
  <Card class="min-w-0 space-y-4 p-4 sm:p-5">
    <div class="flex flex-wrap items-center gap-2">
      <h2 class="mr-auto font-semibold">流量排行 <span v-if="result?.enabled === false" class="text-xs font-normal text-muted-foreground">已暂停统计</span></h2>
      <div class="order-last flex rounded-lg bg-muted p-1 max-sm:w-full sm:order-none">
        <Button v-for="d in dimensions" :key="d.id" size="sm" class="flex-1 px-2 sm:px-3"
          :variant="by === d.id ? 'default' : 'ghost'" :aria-pressed="by === d.id" @click="by = d.id">{{ d.name }}</Button>
      </div>
      <select v-model="period" aria-label="排行时间范围" class="h-9 rounded-lg border border-input bg-card px-2 text-xs">
        <option value="today">今天</option>
        <option v-if="days > 1" value="yesterday">昨天</option>
        <option v-if="days >= 7" value="week">近 7 天</option>
        <option v-if="days === 3 || days === 30" value="retained">近 {{ days }} 天</option>
      </select>
      <Button size="icon" variant="outline" aria-label="刷新排行" :disabled="loading" @click="load(result?.page)">
        <RefreshCw class="size-3.5" :class="{ 'animate-spin': loading }" />
      </Button>
    </div>
    <div v-if="failed" class="py-5 text-center text-sm text-muted-foreground">读取排行失败，请刷新重试</div>
    <div v-else-if="!result?.count" class="rounded-lg bg-muted/40 p-5 text-center text-sm text-muted-foreground">
      {{ loading ? '正在读取…' : '所选时段暂无可归类的流量' }}
    </div>
    <div v-else class="space-y-3 text-xs tabular-nums">
      <div class="flex justify-between text-muted-foreground">
        <span>共 {{ result.count }} 项 · 按总流量排序</span>
        <span>已归类 {{ formatBytes(result.total) }}</span>
      </div>
      <div v-for="(row, i) in result.rows" :key="row.name" class="flex items-center gap-3">
        <span class="min-w-5 text-center font-medium text-muted-foreground">{{ (result.page - 1) * 5 + i + 1 }}</span>
        <div class="min-w-0 flex-1 space-y-1.5">
          <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
            <button v-if="by !== 'destination'" type="button" :title="row.name" :aria-label="'查看流量明细 ' + row.name"
              class="flex min-w-0 flex-1 cursor-pointer items-center gap-1 text-left text-sm font-medium text-primary hover:underline"
              @click="selected = row.name">
              <span class="truncate">{{ row.name }}</span><ChevronRight class="size-3.5 shrink-0" />
            </button>
            <span v-else class="min-w-0 flex-1 truncate text-sm font-medium" :title="row.name">{{ row.name }}</span>
            <span class="text-muted-foreground max-sm:order-last max-sm:w-full">
              <span class="text-emerald-500">↓</span> {{ formatBytes(row.down) }}
              <span class="ml-3 text-blue-500">↑</span> {{ formatBytes(row.up) }}
            </span>
            <span class="w-20 text-right font-semibold">{{ formatBytes(row.up + row.down) }}</span>
            <span class="w-12 text-right text-muted-foreground">{{ ((row.up + row.down) / result.total * 100).toFixed(1) }}%</span>
          </div>
          <div class="flex h-1.5 overflow-hidden rounded-full bg-muted">
            <div class="bg-emerald-500" :style="{ width: row.down / result.total * 100 + '%' }" />
            <div class="bg-blue-500" :style="{ width: row.up / result.total * 100 + '%' }" />
          </div>
        </div>
      </div>
    </div>
    <div v-if="result && result.pages > 1" class="flex items-center justify-end gap-2 border-t border-border pt-3 text-xs text-muted-foreground">
        <Button size="icon" variant="outline" aria-label="排行上一页" :disabled="loading || result.page <= 1" @click="load(result.page - 1)"><ChevronLeft class="size-4" /></Button>
        <select aria-label="排行页码" :value="result.page" class="h-8 rounded border border-input bg-card px-1"
          @change="load(Number(($event.target as HTMLSelectElement).value))">
          <option v-for="n in result.pages" :key="n" :value="n">{{ n }} / {{ result.pages }}</option>
        </select>
        <Button size="icon" variant="outline" aria-label="排行下一页" :disabled="loading || result.page >= result.pages" @click="load(result.page + 1)"><ChevronRight class="size-4" /></Button>
    </div>
  </Card>
  <TrafficDetail v-if="selected" :by="by" :name="selected" :initial-period="period" :days="days" @close="selected = ''" />
</template>
