<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { toast } from '@/lib/toast'
import { RefreshCw } from 'lucide-vue-next'
import SearchField from '@/components/ui/SearchField.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

const rules = ref<Array<{ index: number; type: string; payload: string; proxy: string }>>([])
const loading = ref(false)
const search = ref('')

const profile = ref('')
const mode = ref('')
const page = ref(1)
const pageSize = 100
const list = ref<HTMLElement>()
const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  return q ? rules.value.filter(r =>
    [r.type, r.payload, r.proxy].join(' ').toLowerCase().includes(q)) : rules.value
})
const pages = computed(() => Math.max(1, Math.ceil(filtered.value.length / pageSize)))
const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
watch(search, () => { page.value = 1 })
watch([search, page, rules], () => list.value?.scrollTo(0, 0))

async function loadRules() {
  loading.value = true
  try {
    const status = await api.systemStatus()
    profile.value = status.activeProfile || '未启用配置'
    page.value = 1
    rules.value = []
    mode.value = ''
    if (!status.mihomo.running || !status.activeProfileId) return
    const [res, runtime] = await Promise.all([api.getRules(), api.runtimeMode()])
    mode.value = runtime.toLowerCase()
    rules.value = (res.rules || []).map((r, i) => ({ ...r, index: i + 1 }))
  } catch (e: any) {
    profile.value = '读取失败'
    mode.value = ''
    rules.value = []
    toast.error('获取规则列表失败', { description: e.message })
  } finally {
    loading.value = false
  }
}

onMounted(loadRules)
</script>

<template>
  <div class="space-y-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">分流规则</h1>
        <p class="text-sm text-muted-foreground mt-0.5">{{ profile }} · 内核已加载 {{ rules.length }} 条 · 匹配 {{ filtered.length }} 条</p>
      </div>
      <div class="flex items-center gap-2 max-md:w-full">
        <SearchField v-model="search" class="max-md:min-w-0 max-md:flex-1" placeholder="搜索规则 / 策略..." wide />
        <Button variant="outline" size="sm" :disabled="loading" @click="loadRules">
          <RefreshCw :class="cn('h-3.5 w-3.5', loading && 'animate-spin')" />
          刷新
        </Button>
      </div>
    </div>

    <p v-if="mode && mode !== 'rule'" class="text-sm text-muted-foreground">当前为{{ mode === 'direct' ? '直连' : '全局' }}模式，以下规则仅在规则模式下参与分流。</p>
    <div v-if="pages > 1" class="flex items-center justify-end gap-3 text-xs">
      <Button variant="outline" size="sm" :disabled="page <= 1" @click="page--">上一页</Button>
      <select v-model.number="page" aria-label="规则页码" class="h-8 rounded border border-input bg-background px-2">
        <option v-for="n in pages" :key="n" :value="n">{{ n }} / {{ pages }}</option>
      </select>
      <Button variant="outline" size="sm" :disabled="page >= pages" @click="page++">下一页</Button>
    </div>
    <Card class="overflow-hidden">
      <div ref="list" class="divide-y divide-border max-h-[65vh] overflow-y-auto">
      <div v-if="filtered.length === 0" class="p-10 text-center text-sm text-muted-foreground">{{ loading ? '正在读取内核规则…' : search ? '没有匹配的规则' : '暂无已加载的规则' }}</div>
      <div
        v-for="r in visible"
        :key="r.index"
        class="flex items-center justify-between gap-3 px-4 py-2.5 text-xs transition-colors hover:bg-muted/30"
      >
        <span class="shrink-0 text-muted-foreground tabular-nums">{{ r.index }}</span>
        <div class="flex flex-1 max-md:flex-col max-md:items-start md:items-center gap-2.5 min-w-0">
          <Badge variant="outline" class="shrink-0 font-mono">{{ r.type }}</Badge>
          <span class="font-mono max-md:break-all md:truncate" :title="r.payload || 'MATCH'">{{ r.payload || 'MATCH' }}</span>
        </div>
        <Badge variant="default" class="max-w-[42%] shrink-0 whitespace-normal break-all">{{ r.proxy }}</Badge>
      </div>
      </div>
    </Card>
  </div>
</template>
