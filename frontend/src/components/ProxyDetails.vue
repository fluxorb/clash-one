<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import ProxyGuideTip from './ProxyGuideTip.vue'
import ProxyFields from './ProxyFields.vue'
import { type ProxyUser, type ProxyDirectory } from '@/lib/api'
import { proxyHost, proxyParameters } from '@/lib/proxyEnv'
import Dialog from './ui/Dialog.vue'
import Button from './ui/Button.vue'
import TrafficDetail from './TrafficDetail.vue'

const props = defineProps<{ user: ProxyUser; directory: ProxyDirectory; guide?: boolean }>()
const emit = defineEmits<{ close: []; finish: []; address: [] }>()
const tab = ref('连接配置')
const sections = computed(() => {
  const { ip, confirmed, port, mixedPort } = props.directory
  return proxyParameters(proxyHost(ip, confirmed, window.location.hostname), port || mixedPort, props.user)
})
// The tab click belongs to step 6. Only a real click opens the traffic view.
const order = [4, 5, 6, 'traffic', 7] as const
const step = ref<typeof order[number]>(4)
const shown = computed(() => {
  const values = sections.value
  if (!props.guide || !values) return values
  const title = step.value === 4 ? '基础连接参数' : step.value === 5 ? '完整代理地址' : 'Docker 容器环境变量'
  return { [title]: values[title] }
})
const tabs = ref<HTMLElement>()

function move(direction: 1 | -1) {
  const next = order[order.indexOf(step.value) + direction]
  if (!next) return direction < 0 ? emit('close') : emit('finish')
  step.value = next
  tab.value = next === 7 ? '流量统计' : '连接配置'
}
function select(item: string) {
  if (!props.guide) tab.value = item
  else if (step.value === 'traffic' && item === '流量统计') move(1)
}
watch(step, () => {
  const dialog = tabs.value?.closest<HTMLElement>('[role="dialog"]')
  if (!dialog) return
  dialog.scrollTop = 0
  const target = step.value === 'traffic' ? '[data-traffic-target]' : '[data-guide-next]'
  dialog.querySelector<HTMLElement>(target)?.focus({ preventScroll: true })
}, { flush: 'post' })
</script>

<template>
  <Dialog :open="true" :title="user.username" :description="user.note" :guided="guide" @update:open="!guide && emit('close')">
    <div ref="tabs" class="mb-4 flex gap-1 rounded-lg bg-muted p-1">
      <button v-for="item in ['连接配置', '流量统计']" :key="item" :aria-pressed="tab === item"
        type="button" :disabled="guide && (step !== 'traffic' || item !== '流量统计')"
        :data-traffic-target="item === '流量统计' ? '' : undefined"
        :aria-describedby="guide && step === 'traffic' && item === '流量统计' ? 'proxy-guide' : undefined"
        class="flex-1 rounded-md py-2 text-sm font-medium text-muted-foreground aria-pressed:bg-card aria-pressed:text-foreground aria-pressed:shadow-sm"
        :class="{ 'guide-focus': guide && step === 'traffic' && item === '流量统计' }"
        @click="select(item)">{{ item }}</button>
    </div>
    <ProxyGuideTip v-if="guide && step === 'traffic'" class="guide-tip mb-5" step="traffic" @back="move(-1)" />
    <div v-if="tab === '连接配置'" class="space-y-4" :inert="guide && step === 'traffic'">
      <p v-if="!user.enabled" class="text-sm text-amber-600">该用户已停用。</p>
      <p v-if="!directory.allowLan" class="text-sm text-amber-600">未开启允许局域网设备连接，其他容器可能无法访问。</p>
      <div v-if="!sections" class="flex flex-wrap items-center justify-between gap-3 text-sm">
        <p>设置代理服务器地址后即可复制连接配置。</p>
        <Button size="sm" variant="outline" @click="emit('address')">设置地址</Button>
      </div>
      <template v-else>
        <section v-for="(rows, title) in shown" :key="title" :class="{ 'guide-focus rounded-lg p-3': guide && step !== 'traffic' }">
          <h3 class="mb-2 text-sm font-semibold">{{ title }}</h3>
          <ProxyFields :rows="rows" :copy-names="title === 'Docker 容器环境变量'" :guided="guide" />
        </section>
      </template>
    </div>
    <div v-else :class="{ 'guide-focus rounded-lg p-3': guide }">
      <p v-if="!directory.traffic.enabled" class="mb-2 text-xs text-muted-foreground">已暂停统计，仅显示保留的记录。</p>
      <TrafficDetail :id="user.id" :days="directory.traffic.retentionDays" :guide="guide && directory.traffic.enabled" />
    </div>
    <ProxyGuideTip v-if="guide && step !== 'traffic'" class="guide-tip mt-5" :step="step" @back="move(-1)" @next="move(1)" />
  </Dialog>
</template>

<style scoped>
.guide-focus, .guide-tip { position: relative; background: var(--card) }
.guide-focus { box-shadow: 0 0 0 2px var(--primary), 0 0 0 200vmax rgb(0 0 0 / 45%) }
.guide-tip::before { content: ''; position: absolute; top: -6px; left: 24px; width: 12px; height: 12px; background: inherit; transform: rotate(45deg) }
.guide-tip[data-step="traffic"]::before { left: 75% }
</style>
