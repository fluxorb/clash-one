<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { ChevronDown, Cpu, Database, Loader2, SlidersHorizontal } from 'lucide-vue-next'
import Button from '@/components/ui/Button.vue'
import Dialog from '@/components/ui/Dialog.vue'
import Switch from '@/components/ui/Switch.vue'
import { api, type Maintenance, type Progress } from '@/lib/api'
import { toast } from '@/lib/toast'
import { formatBytes } from '@/lib/utils'
import { visibleVersions } from '@/lib/versions'

const props = defineProps<{ current?: string; disabled?: boolean; cached?: string[] | null }>()
const prefs = reactive({ directUpdates: false, autoGeo: false, geoDays: 7, geoTime: '04:00' })
const emit = defineEmits<{ changed: []; saved: [value: typeof prefs] }>()
const busy = defineModel<boolean>('busy', { default: false })
const opened = ref(false)
const sections = [
  { title: 'Mihomo 内核', icon: Cpu },
  { title: 'Geo 数据库', icon: Database },
  { title: '更新设置', icon: SlidersHorizontal },
]
const section = ref(0)
const info = ref<Maintenance>()
const versions = ref<string[]>([])
const rows = computed(() => visibleVersions(versions.value, props.current))
const chosen = ref('')
const failure = ref('')
const result = ref('')
const geoDaysError = ref('')
const geoTimeError = ref('')
const progress = ref<Progress>()
const percent = computed(() => {
  const p = progress.value
  return p?.total ? Math.min(100, Math.floor(p.bytes * 100 / p.total)) : 0
})
type Action = Parameters<typeof api.maintain>[0]
const confirmation = ref<{ action: Action; name: string; restore: boolean; task: string }>()

async function open() {
  section.value = 0
  versions.value = props.cached || []
  chosen.value = versions.value[0] || ''
  opened.value = true
  busy.value = true
  info.value = undefined
  failure.value = result.value = ''
  try {
    const [maintenance, settings] = await Promise.all([api.maintenance(), api.getSettings()])
    info.value = maintenance
    const { directUpdates, autoGeo, geoDays, geoTime } = settings
    Object.assign(prefs, { directUpdates, autoGeo, geoDays, geoTime })
  } catch (e: any) {
    failure.value = e.message
  } finally {
    busy.value = false
  }
}

async function save() {
  geoDaysError.value = ''
  geoTimeError.value = ''
  if (prefs.autoGeo) {
    const d = Number(prefs.geoDays)
    if (!Number.isInteger(d) || d < 1 || d > 30) {
      geoDaysError.value = '周期需为 1 至 30 天'
    }
    if (!prefs.geoTime) {
      geoTimeError.value = '请选择更新时间'
    }
    if (geoDaysError.value || geoTimeError.value) return
  }
  busy.value = true
  failure.value = result.value = ''
  try {
    await api.saveUpdates(prefs)
    emit('saved', { ...prefs })
    emit('changed')
    toast.success('更新设置已保存')
  } catch (e: any) {
    failure.value = e.message
  } finally {
    busy.value = false
  }
}

function run(action: Action, name = '', restore = false) {
  if (busy.value) return
  const core = action === 'core-update'
  const target = core ? 'Mihomo ' + (restore ? info.value?.builtin : chosen.value) : name || '全部 Geo 数据库'
  const task = action === 'core-versions' ? '检查版本' : (restore ? '恢复内置 ' : core ? '切换至 ' : '更新 ') + target
  confirmation.value = { action, name, restore, task }
  if (action === 'core-versions') execute()
}

async function execute() {
  if (!confirmation.value || busy.value) return
  const { action, name, restore, task } = confirmation.value
  confirmation.value = undefined
  const check = action === 'core-versions'
  busy.value = true
  failure.value = result.value = ''
  progress.value = { stage: '正在准备', total: 0, bytes: 0, speed: 0 }
  try {
    const res = await api.maintain(action, {
      direct: prefs.directUpdates, name, restore, version: action === 'core-update' && !restore ? chosen.value : undefined,
    }, p => progress.value = p)
    if (check) {
      versions.value = res.versions || []
      chosen.value = versions.value[0] || ''
      emit('changed')
    } else {
      result.value = res.message
    }
    toast.success(res.message)
  } catch (e: any) {
    failure.value = task + '失败 · ' + e.message
    toast.error(task + '失败', { description: e.message })
  } finally {
    if (!check) {
      emit('changed')
      try { info.value = await api.maintenance() } catch { failure.value += ' 无法刷新内核信息' }
    }
    progress.value = undefined
    busy.value = false
  }
}
</script>

<template>
  <slot v-if="$slots.default" :open="open" />
  <Button v-else variant="outline" :disabled="disabled || busy" @click="open"><Cpu class="size-4" />内核管理</Button>
  <Dialog :open="opened" title="内核管理" class="max-w-xl" @update:open="v => { if (!busy) opened = v }">
    <div v-if="progress" role="status" class="sticky top-0 z-10 mb-4 space-y-2 rounded-lg border border-primary/25 bg-card p-3 text-sm shadow-sm">
      <div class="flex items-center gap-2">
        <Loader2 class="size-4 animate-spin text-primary" />{{ progress.stage }}
        {{ progress.file || (progress.total ? 'Mihomo ' + chosen : '') }}
        <span v-if="(progress.count || 0) > 1">({{ progress.index }}/{{ progress.count }})</span>
        <span v-if="progress.total" class="ml-auto tabular-nums">{{ percent }}%</span>
      </div>
      <template v-if="progress.total">
        <div role="progressbar" aria-label="文件下载" :aria-valuenow="percent" class="h-1.5 overflow-hidden rounded-full bg-primary/15">
          <div class="h-full bg-primary transition-all" :style="{ width: percent + '%' }" />
        </div>
        <div class="flex justify-between text-xs tabular-nums">
          <span>{{ formatBytes(progress.bytes) }} / {{ formatBytes(progress.total) }}</span>
          <span>{{ formatBytes(progress.speed) }}/s</span>
        </div>
      </template>
    </div>
    <p v-if="failure" role="alert" class="mb-3 text-sm text-destructive break-words">{{ failure }}</p>
    <p v-else-if="result" role="status" class="mb-3 text-sm text-emerald-600">{{ result }}</p>
    <p v-else-if="!info && busy">正在读取内核信息…</p>
    <div v-if="info" class="divide-y divide-border rounded-xl border border-border">
      <section v-for="(item, i) in sections" :key="item.title">
        <button type="button" class="flex w-full cursor-pointer items-center gap-2 p-4 text-sm font-medium transition-colors hover:bg-muted/40" :disabled="busy" :aria-expanded="section === i"
          @click="section = section === i ? -1 : i">
          <component :is="item.icon" class="size-4 text-primary" />{{ item.title }}
          <ChevronDown class="ml-auto size-4 transition-transform" :class="{ 'rotate-180': section === i }" />
        </button>
        <div v-if="section === i" class="space-y-4 px-4 pb-4 text-sm">
          <template v-if="i === 0">
            <div class="flex items-center justify-between gap-2">
              <span>当前版本 <b>{{ current || '未知' }}</b></span>
              <Button size="sm" variant="outline" :disabled="busy" @click="run('core-versions')">检查版本</Button>
            </div>
            <div v-if="versions.length" class="max-h-[38vh] divide-y divide-border overflow-auto rounded-lg border border-border">
              <label v-for="v in rows" :key="v" class="flex cursor-pointer flex-wrap items-center gap-2 px-3 py-2.5 hover:bg-accent"
                :class="{ 'bg-primary/5': chosen === v }">
                <input v-model="chosen" type="radio" name="version" :value="v" :disabled="busy || !info.canSwitch" class="accent-primary" />
                <span class="font-mono">{{ v }}</span>
                <span v-if="v === versions[0]" class="rounded bg-emerald-500/15 px-1.5 py-0.5 text-xs text-emerald-700 dark:text-emerald-400">最新版</span>
                <span v-if="v === current" class="rounded bg-primary/10 px-1.5 py-0.5 text-xs text-primary">当前版本</span>
                <span v-if="v === info.builtin" class="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">内置版本</span>
              </label>
            </div>
            <p class="text-xs text-muted-foreground">内置 {{ info.builtin || '未知' }} · {{ info.canSwitch ? '仅支持官方稳定版，切换失败时自动尝试回滚。' : '切换内核需要 Linux 容器和可用的校验密钥。' }}</p>
            <div class="flex flex-wrap justify-end gap-2">
              <Button size="sm" variant="outline" :disabled="busy || !info.canSwitch || !info.downloaded" @click="run('core-update', '', true)">恢复内置内核</Button>
              <Button size="sm" :disabled="busy || !info.canSwitch || !chosen || chosen === current" @click="run('core-update')">下载并切换</Button>
            </div>
          </template>
          <template v-else-if="i === 1">
        <div class="divide-y divide-border">
          <div v-for="db in info.databases" :key="db.name" class="flex items-center justify-between gap-3 py-2">
            <div class="flex flex-col gap-1 sm:flex-row sm:items-center sm:gap-4">
              <span class="text-sm font-mono sm:w-32">{{ db.name }}</span>
              <span class="text-xs text-muted-foreground tabular-nums">{{ formatBytes(db.size) }} · {{ db.modified ? '本地写入 ' + new Date(db.modified * 1000).toLocaleString('zh-CN') : '未找到文件' }}</span>
            </div>
            <Button size="sm" variant="outline" :disabled="busy" @click="run('geo-update', db.name)">更新</Button>
          </div>
        </div>
        <div class="flex flex-wrap gap-2">
          <Button size="sm" :disabled="busy" @click="run('geo-update')">全部更新</Button>
          <Button size="sm" variant="outline" :disabled="busy" @click="run('geo-update', '', true)">恢复内置数据库</Button>
        </div>

          </template>
          <form v-else class="space-y-4" novalidate @submit.prevent="save">
            <div class="flex items-center justify-between gap-3">使用内核代理下载更新
              <Switch aria-label="使用内核代理下载更新" :model-value="!prefs.directUpdates" :disabled="busy" @update:model-value="prefs.directUpdates = !$event" />
            </div>
            <div class="flex items-center justify-between gap-3">自动更新 Geo 数据库
              <Switch v-model="prefs.autoGeo" aria-label="自动更新数据库" :disabled="busy" />
            </div>
            <div v-if="prefs.autoGeo" class="space-y-2">
              <div class="flex flex-wrap items-center gap-3">
                <label class="flex items-center gap-1.5">每
                  <input v-model.number="prefs.geoDays" type="number" min="1" max="30"
                    :class="['h-8 w-16 rounded-lg border bg-background px-2 text-center text-sm focus:outline-none focus:ring-2', geoDaysError ? 'border-destructive ring-2 ring-destructive/20' : 'border-input focus:ring-ring']"
                    @input="geoDaysError = ''" />
                  天
                </label>
                <label class="flex items-center gap-1.5">容器时间
                  <input v-model="prefs.geoTime" type="time"
                    :class="['h-8 rounded-lg border bg-background px-2 text-sm focus:outline-none focus:ring-2', geoTimeError ? 'border-destructive ring-2 ring-destructive/20' : 'border-input focus:ring-ring']"
                    @input="geoTimeError = ''" />
                </label>
              </div>
              <p v-if="geoDaysError || geoTimeError" class="text-xs text-destructive">{{ [geoDaysError, geoTimeError].filter(Boolean).join('；') }}</p>
            </div>
            <p class="text-xs text-muted-foreground">代理选项立即用于手动下载。保存后将记住设置，数据库更新生效时会重启内核。</p>
            <Button size="sm" :disabled="busy" type="submit">保存更新设置</Button>
          </form>
        </div>
      </section>
    </div>
    <Dialog :open="!!confirmation" title="确认操作" class="max-w-sm" @update:open="v => { if (!v) confirmation = undefined }">
      <p class="text-sm">{{ confirmation?.task }}？</p>
      <p v-if="confirmation?.action === 'core-update'" class="mt-2 text-sm">当前版本 {{ current || '未知' }}，失败时将自动尝试回滚。</p>
      <p class="my-3 text-sm text-muted-foreground">生效时将重启内核，代理连接会短暂中断。</p>
      <div class="flex justify-end gap-2"><Button variant="outline" @click="confirmation = undefined">取消</Button><Button @click="execute">确认</Button></div>
    </Dialog>
  </Dialog>
</template>
