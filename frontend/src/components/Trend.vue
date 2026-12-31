<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { formatBytes } from '@/lib/utils'
import type { Sample } from '@/lib/api'
const props = defineProps<{ samples: Sample[]; now: number; minutes: number; connections?: boolean }>()
const id = useId()
const cursor = ref<number>()
const duration = computed(() => props.minutes * 60)
const time = (t: number) => new Date(t * 1000).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', second: props.minutes === 1 ? '2-digit' : undefined, hour12: false })
const format = (n: number) => props.connections ? String(Math.round(n)) : formatBytes(n) + '/s'
const data = computed(() => {
  const step = Math.max(1, duration.value / (props.minutes === 60 ? 360 : props.minutes === 30 ? 360 : 300))
  const buckets: { at: number; a: number; b: number; n: number; x: number }[] = []
  for (const p of props.samples) {
    const age = props.now - p.at
    if (age < 0 || age >= duration.value || (props.connections && p.tcp < 0)) continue
    const at = p.at - p.at % step
    let item = buckets.at(-1)
    if (!item || item.at !== at) {
      item = { at, a: 0, b: 0, n: 0, x: 0 }
      buckets.push(item)
    }
    item.a += props.connections ? p.tcp : p.up
    item.b += props.connections ? p.udp : p.down
    item.n++
    item.x = 600 * (1 - age / duration.value)
  }
  return buckets.map(p => ({ ...p, a: p.a / p.n, b: p.b / p.n }))
})
const max = computed(() => Math.max(4, Math.ceil(Math.max(0,...data.value.flatMap(p => [p.a,p.b])) / 4) * 4))
const lines = computed(() => (['a', 'b'] as const).map(k => {
  const groups: { start: number; d: string }[] = []
  data.value.forEach((p,i) => {
    if (!i || p.at - data.value[i-1].at > Math.max(3, duration.value / 150)) groups.push({ start: p.x, d: '' })
    const g = groups.at(-1)!
    g.d += (g.d ? ' L' : 'M') + p.x + ',' + (134 - p[k] * 128 / max.value)
  })
  return groups
}))
const hovered = computed(() => cursor.value == null ? null : data.value.find(p => Math.abs(p.x - cursor.value!) <= Math.max(2, 300 / duration.value)))
function hover(e: PointerEvent) {
  const rect = (e.currentTarget as HTMLElement).getBoundingClientRect()
  cursor.value = (e.clientX - rect.left) / rect.width * 600
}
</script>
<template>
  <div class="relative my-4 pl-16 text-[10px] dark:text-xs tabular-nums text-muted-foreground">
    <div class="absolute inset-y-0 left-0 flex h-[140px] flex-col justify-between">
      <span v-for="n in [4,3,2,1,0]" :key="n">{{ format(max*n/4) }}</span>
    </div>
    <div class="relative" @pointermove="hover" @pointerleave="cursor = undefined">
      <svg class="h-[140px] w-full overflow-visible" viewBox="0 0 600 140" preserveAspectRatio="none" aria-hidden="true">
        <path v-for="y in [6,38,70,102,134]" :key="y" :d="'M0 ' + y + 'h600'" stroke="currentColor" stroke-opacity=".2" stroke-dasharray="4 5" />
        <g v-for="(groups,i) in lines" :key="i" :color="i ? '#10b981' : '#3b82f6'">
          <linearGradient :id="id+i" x2="0" y2="1">
            <stop stop-color="currentColor" stop-opacity=".22" /><stop offset="1" stop-color="currentColor" stop-opacity=".01" />
          </linearGradient>
          <g v-for="g in groups" :key="g.start">
            <path :d="g.d + ' V134 H' + g.start + ' Z'" :fill="'url(#'+id+i+')'" />
            <path :d="g.d" fill="none" stroke="currentColor" stroke-width="2" vector-effect="non-scaling-stroke" stroke-linejoin="round" />
          </g>
        </g>
        <line
          v-if="hovered"
          :x1="hovered.x" :x2="hovered.x" y1="6" y2="134"
          stroke="currentColor" stroke-opacity=".45" stroke-width="1" stroke-dasharray="3 3"
          vector-effect="non-scaling-stroke"
        />
      </svg>
      <template v-if="hovered">
        <span
          class="pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-blue-500 ring-2 ring-card"
          :style="{ left: hovered.x / 6 + '%', top: (134 - hovered.a * 128 / max) + 'px' }"
        />
        <span
          class="pointer-events-none absolute size-2 -translate-x-1/2 -translate-y-1/2 rounded-full bg-emerald-500 ring-2 ring-card"
          :style="{ left: hovered.x / 6 + '%', top: (134 - hovered.b * 128 / max) + 'px' }"
        />
      </template>
      <div class="flex justify-between"><span v-for="n in [2,1,0]" :key="n">{{ now ? time(now - n*duration/2) : '—' }}</span></div>
      <div
        v-if="hovered"
        class="pointer-events-none absolute top-1 z-10 w-max rounded-lg border border-border bg-popover/95 px-2.5 py-1.5 text-xs shadow-md backdrop-blur-xs"
        :style="{ left: hovered.x / 6 + '%', transform: hovered.x > 300 ? 'translateX(calc(-100% - 8px))' : 'translateX(8px)' }"
      >
        <div class="mb-0.5 text-[11px] font-medium text-muted-foreground">{{ time(hovered.at) }}</div>
        <div class="flex items-center gap-1.5 text-blue-500 font-medium"><span class="size-1.5 rounded-full bg-blue-500" />{{ connections ? 'TCP' : '上传' }} {{ format(hovered.a) }}</div>
        <div class="flex items-center gap-1.5 text-emerald-500 font-medium"><span class="size-1.5 rounded-full bg-emerald-500" />{{ connections ? 'UDP' : '下载' }} {{ format(hovered.b) }}</div>
      </div>
    </div>
  </div>
</template>
