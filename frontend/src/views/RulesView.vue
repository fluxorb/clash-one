<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { toast } from '@/lib/toast'
import { RefreshCw, Search, X } from 'lucide-vue-next'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import { api } from '@/lib/api'
import { cn } from '@/lib/utils'

const rules = ref<Array<{ type: string; payload: string; proxy: string }>>([])
const loading = ref(false)
const search = ref('')

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return rules.value.slice(0, 300)
  return rules.value
    .filter(
      (r) =>
        r.payload.toLowerCase().includes(q) ||
        r.proxy.toLowerCase().includes(q) ||
        r.type.toLowerCase().includes(q)
    )
    .slice(0, 300)
})

async function loadRules() {
  loading.value = true
  try {
    const res = await api.getRules()
    rules.value = res.rules || []
  } catch (e: any) {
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
        <p class="text-sm text-muted-foreground mt-0.5">当前生效共 {{ rules.length }} 条规则（最多展示前 300 条匹配项）</p>
      </div>
      <div class="flex items-center gap-2">
        <div class="relative">
          <Search class="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
          <input
            v-model="search"
            type="text"
            placeholder="搜索规则 / 策略..."
            class="h-8 w-56 rounded-lg border border-input bg-background pl-8 pr-7 text-xs focus:outline-none focus:ring-2 focus:ring-ring"
          />
          <button v-if="search" type="button" aria-label="清空搜索" @click="search = ''"
            class="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground cursor-pointer">
            <X class="h-3.5 w-3.5" />
          </button>
        </div>
        <Button variant="outline" size="sm" :disabled="loading" @click="loadRules">
          <RefreshCw :class="cn('h-3.5 w-3.5', loading && 'animate-spin')" />
          刷新
        </Button>
      </div>
    </div>

    <Card class="divide-y divide-border overflow-hidden">
      <div v-if="filtered.length === 0" class="p-10 text-center text-sm text-muted-foreground">暂无规则数据</div>
      <div
        v-for="(r, idx) in filtered"
        :key="idx"
        class="flex items-center justify-between gap-3 px-4 py-2.5 text-xs hover:bg-muted/30"
      >
        <div class="flex items-center gap-2.5 min-w-0">
          <Badge variant="outline" class="shrink-0 font-mono">{{ r.type }}</Badge>
          <span class="font-mono truncate">{{ r.payload || 'MATCH' }}</span>
        </div>
        <Badge variant="default" class="shrink-0">{{ r.proxy }}</Badge>
      </div>
    </Card>
  </div>
</template>
