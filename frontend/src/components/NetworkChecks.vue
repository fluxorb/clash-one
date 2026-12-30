<script setup lang="ts">
import { computed, ref } from 'vue'
import { Activity, ChevronDown } from 'lucide-vue-next'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import { api } from '@/lib/api'
import ProxyCheck from './ProxyCheck.vue'

const tab = ref('网站测试')
const sites = [
  { name: 'Google', icon: 'google.ico' },
  { name: 'GitHub', icon: 'github.png' },
  { name: 'YouTube', icon: 'youtube.png' },
  { name: 'ChatGPT', icon: 'chatgpt.png' },
  { name: 'Cloudflare', icon: 'cloudflare.png' },
  { name: '百度', icon: 'baidu.ico' },
]
const results = ref<Record<string, { text: string; tone: string; status?: number }>>({})
const pending = ref(new Set<string>())
async function probe(name: string) {
  if (pending.value.has(name)) return
  pending.value.add(name)
  try {
    const { ms, status } = await api.probe(name)
    results.value[name] = {
      text: ms + ' ms',
      status,
      tone: status >= 400 ? 'text-amber-500' : ms <= 200 ? 'text-emerald-500' : ms < 1000 ? 'text-amber-500' : 'text-red-500',
    }
  } catch (e: any) {
    results.value[name] = { text: e.message === '超时' ? '超时' : '失败', tone: 'text-red-500' }
  } finally { pending.value.delete(name) }
}
const domain = ref('example.com')
const type = ref('A')
const querying = ref(false)
const answer = ref('')
const valid = computed(() => domain.value.length <= 253 && domain.value.split('.').every(part => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i.test(part)))
async function query() {
  if (!valid.value || querying.value) return
  querying.value = true
  const start = performance.now()
  try {
    const data = await api.dns(domain.value, type.value)
    const addresses = (data.Answer || []).filter(x => x.type === (type.value === 'A' ? 1 : 28)).map(x => x.data)
    const fake = addresses.some(ip => /^198\.(18|19)\./.test(ip))
    answer.value = addresses.length ? Math.round(performance.now() - start) + ' ms · ' + (fake ? '疑似 Fake-IP · ' : '') + addresses.join('、')
      : '无对应记录' + (data.Status ? ' · DNS 状态码 ' + data.Status : '')
  } catch { answer.value = '查询失败，请检查内核 DNS 设置' }
  finally { querying.value = false }
}
</script>
<template>
  <Card class="flex min-w-0 flex-col gap-4 p-5">
    <div class="flex min-h-8 flex-wrap items-center justify-between gap-2">
      <div class="flex gap-4 font-semibold">
        <button v-for="name in ['网站测试', 'DNS 测试', '代理自检']" :key="name" type="button" class="cursor-pointer transition-colors hover:text-primary"
          :class="tab === name ? 'text-primary' : 'text-muted-foreground'" :aria-pressed="tab === name" @click="tab = name">{{ name }}</button>
      </div>
      <Button v-if="tab === '网站测试'" variant="outline" size="sm" :disabled="!!pending.size" @click="sites.forEach(site => probe(site.name))"><Activity class="size-4" />全部测试</Button>
    </div>
    <div v-if="tab === '网站测试'" class="grid flex-1 auto-rows-fr gap-2.5 sm:grid-cols-2 xl:grid-cols-3">
      <button v-for="{ name, icon } in sites" :key="name" :disabled="pending.has(name)"
        :aria-label="'测试 ' + name" :aria-busy="pending.has(name)"
        class="flex h-full min-h-12 cursor-pointer items-center gap-2 rounded-lg border border-border bg-muted/40 px-2.5 py-3 text-xs transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-wait"
        @click="probe(name)">
        <img :src="'/sites/' + icon" alt="" width="24" height="24" class="size-6 shrink-0 rounded-md object-contain"
          :class="{ 'bg-white p-0.5': name === 'GitHub' || name === 'ChatGPT' }" />
        {{ name }}
        <span aria-live="polite" class="ml-auto flex flex-col items-end whitespace-nowrap tabular-nums">
          <span v-if="pending.has(name)" class="text-muted-foreground">测试中</span>
          <template v-else-if="results[name]">
            <span :class="results[name].tone">{{ results[name].text }}</span>
            <span v-if="(results[name].status ?? 0) >= 400" class="text-[10px] text-amber-500">HTTP {{ results[name].status }}</span>
          </template>
          <span v-else class="font-medium text-primary">测试</span>
        </span>
      </button>
    </div>
    <ProxyCheck v-else-if="tab === '代理自检'" />
    <form v-else class="flex flex-1 flex-col justify-between gap-4 rounded-lg border border-border bg-muted/40 p-4 text-sm" novalidate @submit.prevent="query">
      <div class="flex flex-wrap gap-2">
        <input v-model.trim="domain" :disabled="querying" aria-label="查询域名" placeholder="输入域名"
          :aria-invalid="!valid"
          :class="[
            'min-w-0 flex-1 rounded-lg border bg-background px-3 focus:outline-none focus:ring-2',
            !valid ? 'border-destructive ring-2 ring-destructive/20 focus:ring-destructive/40' : 'border-input focus:ring-ring',
          ]"
          @input="answer = ''" />
        <div class="relative">
          <select v-model="type" :disabled="querying" aria-label="记录类型" class="appearance-none rounded-lg border border-input bg-background py-[7px] pl-2.5 pr-7 text-xs leading-4 focus:outline-none focus:ring-2 focus:ring-ring" @change="answer = ''"><option>A</option><option>AAAA</option></select>
          <ChevronDown class="pointer-events-none absolute right-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
        </div>
        <Button type="submit" size="sm" :disabled="!valid || querying">开始测试</Button>
      </div>
      <p class="break-all text-xs" :class="!valid ? 'text-destructive' : 'text-muted-foreground'" role="status">
        {{ querying ? '查询中…' : !valid ? '请填写有效域名' : answer || '通过 Mihomo 内核查询域名解析记录' }}
      </p>
    </form>
  </Card>
</template>
