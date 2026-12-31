<script setup lang="ts">
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { toast } from '@/lib/toast'
import {
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  ClipboardPaste,
  Code2,
  FileCode2,
  Link2,
  Loader2,
  Pencil,
  Play,
  RefreshCw,
  Save,
  SlidersHorizontal,
  Trash2,
  AlertCircle,
  Sparkles,
} from 'lucide-vue-next'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import Badge from '@/components/ui/Badge.vue'
import Switch from '@/components/ui/Switch.vue'
import Dialog from '@/components/ui/Dialog.vue'
import YamlEditor from '@/components/YamlEditor.vue'
import { api, type PreviewResult, type Profile, type ProfileTemplate, type SubscriptionInfo } from '@/lib/api'
import { cn, formatBytes, formatRelativeTime } from '@/lib/utils'

const emit = defineEmits<{ (e: 'changed'): void }>()

const TEMPLATE_OPTIONS: Array<{ value: ProfileTemplate; label: string; shortLabel: string; desc: string }> = [
  {
    value: 'acl4ssr',
    label: 'ACL4SSR 增强版',
    shortLabel: 'ACL4SSR 增强版',
    desc: '按服务分流，支持流媒体、AI 和去广告',
  },
  {
    value: 'regional-auto',
    label: '全球地区智能分流',
    shortLabel: '地区智能分流',
    desc: '按地区分组，自动测速并隐藏空分组',
  },
]

const profiles = ref<Profile[]>([])
const activeId = ref('')
const loading = ref(false)
const updatingMap = reactive<Record<string, boolean>>({})
const activatingId = ref('')
const updatingAll = ref(false)

// Add / Edit config modal (Clash Verge style)
const modalOpen = ref(false)
const editingId = ref<string | null>(null)
const submitting = ref(false)
const previewing = ref(false)
const previewResult = ref<PreviewResult | null>(null)
const showAdvanced = ref(false)
const nameInputRef = ref<HTMLInputElement | null>(null)
const sourceInput = ref<HTMLTextAreaElement | null>(null)
const formErrors = reactive({
  name: '',
  url: '',
  rawContent: '',
})
const fileEditorError = ref('')

function clearFormErrors() {
  formErrors.name = ''
  formErrors.url = ''
  formErrors.rawContent = ''
}

function profileForm(type: Profile['type'], p?: Profile) {
  const interval = p?.updateInterval ?? (type === 'remote' ? 1440 : 0)
  return {
    type, name: p?.name ?? '', description: p?.description || '',
    url: p?.url || '', rawContent: p?.rawContent || '',
    useTemplate: p?.useTemplate ?? true, template: p?.template || 'acl4ssr' as ProfileTemplate,
    prefix: p?.prefix || '', userAgent: p?.userAgent || '', httpTimeout: p?.httpTimeout || 25,
    updateInterval: interval, autoUpdate: (p?.autoUpdate ?? true) && interval > 0,
    useSystemProxy: !!p?.useSystemProxy, useCoreProxy: !!p?.useCoreProxy,
    allowInsecure: !!p?.allowInsecure, activate: !p,
  }
}
const form = reactive(profileForm('remote'))

const links = computed(() => form.type !== 'remote' ? [] : form.url
  .split(/\r?\n|\|(?=\s*(?:sub:|proxy:)?[a-z][\w+.-]*:\/\/)/i)
  .map(s => s.trim()).filter(s => s && !s.startsWith('#')))
const fixedOnly = computed(() => links.value.length > 0 && links.value.every(link =>
  !/^sub:/i.test(link) && (!/^https?:\/\//i.test(link) || /^https?:\/\/[^/?#]+:\d+\/?(?:#.*)?$/i.test(link))))
const aggregate = computed(() => fixedOnly.value || links.value.length > 1)
const scheduled = computed(() => form.type === 'remote' && !fixedOnly.value && form.autoUpdate && Number(form.updateInterval) > 0)
const canRefresh = (p: Profile) => p.type === 'remote' && !p.fixedOnly
const templateEnabled = computed(() => aggregate.value || form.useTemplate)
const sourceKey = computed(() => form.type === 'remote' ? 'url' : 'rawContent')
const sourceLabel = computed(() => form.type === 'remote' ? '订阅地址' : '节点链接')
const previewInput = computed(() => form[sourceKey.value])
const networkOptions = {
  useSystemProxy: '使用系统代理更新',
  useCoreProxy: '使用内核代理更新',
  allowInsecure: '允许无效证书（危险）',
}
const previewOptions = computed(() => ({
  type: form.type, prefix: form.prefix, userAgent: form.userAgent,
  httpTimeout: Number(form.httpTimeout) || 0, useSystemProxy: form.useSystemProxy,
  useCoreProxy: form.useCoreProxy, allowInsecure: form.allowInsecure,
}))
watch([previewInput, previewOptions], () => { previewResult.value = null })

// Right-click context menu
const contextMenu = reactive({ open: false, x: 0, y: 0, profile: null as Profile | null })
const menuActions = computed(() => {
  const p = contextMenu.profile
  if (!p) return []
  return [
    { label: '使用此配置', icon: Play, run: handleActivate, hidden: p.id === activeId.value },
    { label: '编辑配置', icon: Pencil, run: openEdit },
    { label: '编辑文件', icon: FileCode2, run: openFileEditor },
    { label: '编辑规则', icon: SlidersHorizontal, run: openRules },
    { label: '查看最终 YAML', icon: Code2, run: handleViewYaml },
    { label: '更新订阅', icon: RefreshCw, run: handleRefresh, hidden: !canRefresh(p) },
  ].filter(action => !action.hidden)
})

// Edit raw file modal (right-click "编辑文件")
const fileEditorOpen = ref(false)
const fileEditorProfile = ref<Profile | null>(null)
const fileEditorContent = ref('')
const fileEditorSaving = ref(false)
const fileEditorFullscreen = ref(false)

// YAML preview modal
const yamlOpen = ref(false)
const yamlTitle = ref('')
const yamlContent = ref('')
const yamlLoading = ref(false)
const yamlFullscreen = ref(false)

async function loadProfiles() {
  loading.value = true
  try {
    const res = await api.listProfiles()
    profiles.value = res.profiles || []
    activeId.value = res.activeProfileId || ''
  } catch (e: any) {
    toast.error('加载订阅列表失败', { description: e.message })
  } finally {
    loading.value = false
  }
}

function openCreate(type: Profile['type'], profile?: Profile) {
  editingId.value = profile?.id ?? null
  Object.assign(form, profileForm(type, profile))
  previewResult.value = null
  showAdvanced.value = false
  clearFormErrors()
  modalOpen.value = true
}

function handleTypeChange(nextType: 'remote' | 'local') {
  form.type = nextType
  formErrors.url = ''
  formErrors.rawContent = ''
  if (!editingId.value) {
    if (nextType === 'remote') {
      if (!form.updateInterval) form.updateInterval = 1440
      form.autoUpdate = true
    } else {
      form.autoUpdate = false
    }
  }
}

function toggleAutoUpdate(enabled: boolean) {
  if (enabled && !(form.updateInterval > 0)) form.updateInterval = 1440
  form.autoUpdate = enabled
}

function openEdit(p: Profile) {
  closeContextMenu()
  openCreate(p.type, p)
}

const RuleEditor = defineAsyncComponent(() => import('@/components/RuleEditor.vue'))
const editingRules = ref<Profile | null>(null)
const fileRevision = ref('')
const fileLoading = ref(false)
let fileRequest = 0

function openRules(p: Profile) {
  closeContextMenu()
  editingRules.value = p
}

async function rulesSaved() {
  editingRules.value = null
  await loadProfiles()
  emit('changed')
}

async function openFileEditor(p: Profile) {
  closeContextMenu()
  fileEditorProfile.value = p
  fileEditorContent.value = ''
  fileEditorFullscreen.value = false
  fileEditorError.value = ''
  fileRevision.value = ''
  fileLoading.value = true
  fileEditorOpen.value = true
  const request = ++fileRequest
  try {
    const result = await api.getProfileFile(p.id)
    if (request !== fileRequest) return
    fileEditorContent.value = result.yaml
    fileRevision.value = result.revision
  } catch (e: any) {
    if (request === fileRequest) fileEditorError.value = e.message
  } finally {
    if (request === fileRequest) fileLoading.value = false
  }
}

async function handleSaveFile() {
  if (!fileEditorProfile.value) return
  if (!fileEditorContent.value.trim()) {
    fileEditorError.value = '文件内容不能为空'
    return
  }
  fileEditorError.value = ''
  fileEditorSaving.value = true
  try {
    const res = await api.updateProfile(fileEditorProfile.value.id, {
      editedFile: fileEditorContent.value,
      fileRevision: fileRevision.value,
    })
    if (res.reloadOk === false) {
      toast.warning('文件已保存，但内核热重载提示异常', { description: res.reloadError })
    } else {
      toast.success(`文件已保存（识别 ${res.profile.nodeCount} 个节点）`)
    }
    fileEditorOpen.value = false
    await loadProfiles()
    emit('changed')
  } catch (e: any) {
    toast.error('保存文件失败', { description: e.message })
  } finally {
    fileEditorSaving.value = false
  }
}

function openContextMenu(e: MouseEvent, p: Profile) {
  const menuW = 196
  const menuH = 300
  const x = Math.min(e.clientX, window.innerWidth - menuW - 8)
  const y = Math.min(e.clientY, window.innerHeight - menuH - 8)
  contextMenu.x = Math.max(8, x)
  contextMenu.y = Math.max(8, y)
  contextMenu.profile = p
  contextMenu.open = true
}

function closeContextMenu() {
  contextMenu.open = false
  contextMenu.profile = null
}

function onKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && contextMenu.open) {
    closeContextMenu()
  }
}

async function handlePreview() {
  const input = previewInput.value
  const options = previewOptions.value
  if (!input.trim()) {
    if (form.type === 'local') {
      formErrors.rawContent = '请粘贴节点链接'
      sourceInput.value?.focus()
    } else {
      formErrors.url = '请填写订阅地址或节点链接'
      sourceInput.value?.focus()
    }
    return
  }
  previewing.value = true
  try {
    const result = await api.previewContent(input, options)
    if (input !== previewInput.value || options !== previewOptions.value) return
    previewResult.value = result
    if (previewResult.value.ok) {
      toast.success(`解析预览成功：识别到 ${previewResult.value.nodeCount} 个节点`)
    } else {
      toast.error('解析失败', { description: previewResult.value.error })
    }
  } catch (e: any) {
    toast.error('解析预览失败', { description: e.message })
  } finally {
    previewing.value = false
  }
}

async function handleSubmit() {
  clearFormErrors()
  let firstInvalid: HTMLElement | null = null
  if (!form.name.trim()) {
    formErrors.name = '请填写配置名称'
    firstInvalid ||= nameInputRef.value
  }
  if (form.type === 'remote' && !form.url.trim()) {
    formErrors.url = '请填写订阅地址或节点链接'
    firstInvalid ||= sourceInput.value
  }
  if (form.type === 'local' && !editingId.value && !form.rawContent.trim()) {
    formErrors.rawContent = '请粘贴节点链接'
    firstInvalid ||= sourceInput.value
  }
  if (formErrors.name || formErrors.url || formErrors.rawContent) {
    firstInvalid?.focus()
    return
  }
  submitting.value = true
  try {
    const payload = {
      ...previewOptions.value, name: form.name, description: form.description,
      useTemplate: templateEnabled.value, template: form.template,
      updateInterval: Number(form.updateInterval) || 0, autoUpdate: scheduled.value,
      url: form.type === 'remote' ? form.url : undefined,
      rawContent: form.type === 'local' && (!editingId.value || form.rawContent.trim()) ? form.rawContent : undefined,
    }
    if (editingId.value) {
      const previous = profiles.value.find(p => p.id === editingId.value)
      if (previous?.fileOverrides && (previous.useTemplate !== payload.useTemplate || previous.template !== payload.template)
        && !confirm('切换模板将清除文件中自定义的分组和规则，确定继续吗？')) return
      const res = await api.updateProfile(editingId.value, payload)
      if (res.reloadOk === false) {
        toast.warning('配置已保存，但内核重载提示异常', { description: res.reloadError })
      } else {
        toast.success('配置已更新并生效')
      }
    } else {
      const res = await api.createProfile({ ...payload, activate: form.activate })
      const desc = `识别格式: ${formatLabel(res.profile.sourceFormat)} · 共 ${res.profile.nodeCount} 个节点`
      if (res.activated && !res.reloadOk) {
        toast.warning(`已导入「${res.profile.name}」，但内核重载未完成`, { description: res.reloadError || desc })
      } else {
        toast.success(`导入成功：${res.profile.name}`, { description: desc })
      }
    }
    modalOpen.value = false
    await loadProfiles()
    emit('changed')
  } catch (e: any) {
    toast.error(editingId.value ? '保存失败' : '导入失败', { description: e.message })
  } finally {
    submitting.value = false
  }
}

async function handleActivate(p: Profile) {
  closeContextMenu()
  if (p.id === activeId.value) return
  activatingId.value = p.id
  try {
    const res = await api.activateProfile(p.id)
    activeId.value = p.id
    if (res.reloadOk) {
      toast.success(`已切换为「${p.name}」`, { description: `内核热重载成功（耗时 ${res.durationMs}ms）` })
    } else {
      toast.warning(`已设为当前配置「${p.name}」`, { description: res.reloadError })
    }
    emit('changed')
  } catch (e: any) {
    toast.error('切换配置失败', { description: e.message })
  } finally {
    activatingId.value = ''
  }
}

async function handleRefresh(p: Profile) {
  closeContextMenu()
  if (!canRefresh(p)) return
  updatingMap[p.id] = true
  const tid = toast.loading(`正在更新「${p.name}」...`)
  try {
    const res = await api.refreshProfile(p.id)
    await loadProfiles()
    if (!res.ok) {
      toast.error(`「${p.name}」更新失败`, { description: res.error || '未知错误' })
    } else if (res.reloadOk === false) {
      toast.warning(`「${p.name}」拉取成功，但热重载失败`, { description: res.reloadError })
    } else {
      toast.success(`「${p.name}」更新成功`, {
        description: res.message || `共 ${res.profile.nodeCount} 个节点（耗时 ${res.durationMs}ms）`,
      })
    }
    emit('changed')
  } catch (e: any) {
    toast.error(`「${p.name}」更新异常`, { description: e.message })
  } finally {
    toast.dismiss(tid)
    updatingMap[p.id] = false
  }
}

async function handleRefreshAll() {
  const remotes = profiles.value.filter(canRefresh)
  if (!remotes.length) {
    toast.info('当前没有需要拉取的远程订阅')
    return
  }
  updatingAll.value = true
  let okCount = 0
  let failCount = 0
  for (const p of remotes) {
    updatingMap[p.id] = true
    try {
      const res = await api.refreshProfile(p.id)
      if (res.ok && res.reloadOk !== false) okCount++
      else failCount++
    } catch {
      failCount++
    } finally {
      updatingMap[p.id] = false
    }
  }
  await loadProfiles()
  emit('changed')
  updatingAll.value = false
  if (failCount === 0) {
    toast.success(`全部远程订阅更新完成（成功 ${okCount} 个）`)
  } else {
    toast.warning(`批量更新结束：成功 ${okCount} 个，失败 ${failCount} 个`, { description: '请查看卡片上的具体错误提示' })
  }
}

async function handleDelete(p: Profile) {
  closeContextMenu()
  if (!confirm(`确定删除配置「${p.name}」吗？`)) return
  try {
    await api.deleteProfile(p.id)
    toast.success(`已删除「${p.name}」`)
    await loadProfiles()
    emit('changed')
  } catch (e: any) {
    toast.error('删除失败', { description: e.message })
  }
}

async function handleViewYaml(p: Profile) {
  closeContextMenu()
  yamlTitle.value = `${p.name} - 生成的最终 config.yaml`
  yamlContent.value = ''
  yamlFullscreen.value = false
  yamlOpen.value = true
  yamlLoading.value = true
  try {
    const res = await api.getProfileYaml(p.id)
    yamlContent.value = res.yaml
  } catch (e: any) {
    yamlContent.value = `# 生成失败: ${e.message}`
  } finally {
    yamlLoading.value = false
  }
}

function formatLabel(fmt?: string) {
  if (fmt === 'clash-yaml') return 'Clash YAML'
  if (fmt === 'base64') return 'Base64 订阅'
  if (fmt === 'uri-list') return '节点链接'
  if (fmt === 'merged') return '聚合节点'
  return '未知格式'
}

function templateBadgeLabel(p: Profile) {
  if (p.fileOverrides) return '自定义配置'
  if (!p.useTemplate && p.sourceFormat === 'clash-yaml') return '原订阅规则'
  const found = TEMPLATE_OPTIONS.find((t) => t.value === p.template)
  return found ? found.shortLabel : 'ACL4SSR 增强版'
}

function usagePercent(info: SubscriptionInfo) {
  if (!info.total) return 0
  const used = (info.upload || 0) + (info.download || 0)
  return Math.max(0, Math.min(100, Math.round((used / info.total) * 100)))
}

function formatExpire(ts?: number) {
  if (!ts) return '长期有效'
  return new Date(ts * 1000).toLocaleDateString('zh-CN')
}

onMounted(() => {
  loadProfiles()
  window.addEventListener('click', closeContextMenu)
  window.addEventListener('scroll', closeContextMenu, true)
  window.addEventListener('keydown', onKeyDown)
})

onBeforeUnmount(() => {
  window.removeEventListener('click', closeContextMenu)
  window.removeEventListener('scroll', closeContextMenu, true)
  window.removeEventListener('keydown', onKeyDown)
})
</script>

<template>
  <div class="space-y-6">
    <!-- Header -->
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-bold tracking-tight">配置管理</h1>
      </div>
      <div data-tour="import" class="flex flex-wrap items-center gap-2 max-md:grid max-md:w-full max-md:grid-cols-3 max-md:[&>button]:gap-1 max-md:[&>button]:px-1">
        <Button variant="outline" size="sm" :disabled="updatingAll" @click="handleRefreshAll">
          <RefreshCw :class="cn('h-4 w-4', updatingAll && 'animate-spin')" />
          全部更新
        </Button>
        <Button variant="secondary" size="sm" @click="openCreate('local')">
          <ClipboardPaste class="h-4 w-4" />
          添加节点
        </Button>
        <Button size="sm" @click="openCreate('remote')">
          <Link2 class="h-4 w-4" />
          添加订阅
        </Button>
      </div>
    </div>

    <!-- Empty state -->
    <Card v-if="!loading && profiles.length === 0" class="px-3 py-10 md:p-12 text-center border-dashed">
      <div class="mx-auto flex h-12 w-12 items-center justify-center rounded-2xl bg-primary/10 text-primary mb-4">
        <Sparkles class="h-6 w-6" />
      </div>
      <h3 class="text-base font-semibold">暂无配置</h3>
      <div class="mt-5 flex flex-wrap items-center justify-center gap-3">
        <Button variant="secondary" @click="openCreate('local')">
          <ClipboardPaste class="h-4 w-4" />
          添加节点
        </Button>
        <Button @click="openCreate('remote')">
          <Link2 class="h-4 w-4" />
          添加订阅
        </Button>
      </div>
    </Card>

    <!-- Profiles Grid -->
    <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-[repeat(auto-fill,minmax(280px,340px))]">
      <Card
        v-for="p in profiles"
        :key="p.id"
        @click="handleActivate(p)"
        @contextmenu.prevent="openContextMenu($event, p)"
        :class="
          cn(
            'group relative flex min-w-0 flex-col p-4 transition-all cursor-pointer hover:shadow-md select-none',
            p.id === activeId
              ? 'border-primary ring-2 ring-primary/20 bg-primary/[0.02]'
              : 'hover:border-primary/40'
          )
        "
      >
        <!-- Top row: title + actions -->
        <div class="flex items-center justify-between gap-2">
          <div class="flex min-w-0 items-center gap-2">
            <h3 class="truncate text-base font-semibold">{{ p.name }}</h3>
            <Badge v-if="p.id === activeId" variant="default" class="shrink-0">使用中</Badge>
            <Loader2 v-if="activatingId === p.id" class="h-3.5 w-3.5 shrink-0 animate-spin text-primary" />
          </div>

          <!-- Action buttons -->
          <div class="flex items-center gap-0.5 shrink-0" @click.stop>
            <Button
              v-if="canRefresh(p)"
              variant="ghost"
              size="icon"
              title="更新订阅"
              :disabled="updatingMap[p.id]"
              @click="handleRefresh(p)"
            >
              <RefreshCw :class="cn('h-4 w-4', updatingMap[p.id] && 'animate-spin text-primary')" />
            </Button>
            <Button variant="ghost" size="icon" title="编辑文件" @click="openFileEditor(p)">
              <FileCode2 class="h-4 w-4" />
            </Button>
            <Button variant="ghost" size="icon" title="编辑配置" @click="openEdit(p)">
              <Pencil class="h-4 w-4" />
            </Button>
            <Button
              variant="ghost"
              size="icon"
              title="删除"
              class="hover:text-destructive"
              @click="handleDelete(p)"
            >
              <Trash2 class="h-4 w-4" />
            </Button>
          </div>
        </div>

        <p v-if="p.description" class="mt-1 truncate text-xs text-muted-foreground">
          {{ p.description }}
        </p>

        <!-- Full-width badges row -->
        <div class="mt-2.5 flex flex-wrap items-center gap-1.5">
          <Badge variant="secondary">{{ p.type === 'local' ? '节点' : '订阅' }}</Badge>
          <Badge variant="outline">{{ p.nodeCount }} 个节点</Badge>
          <Badge variant="outline">{{ templateBadgeLabel(p) }}</Badge>
        </div>

        <!-- Traffic info if available -->
        <div v-if="p.userInfo && p.userInfo.total > 0" class="mt-4 space-y-1.5">
          <div class="flex items-center justify-between text-xs tabular-nums text-muted-foreground">
            <span>
              已用 {{ formatBytes((p.userInfo.upload || 0) + (p.userInfo.download || 0)) }} /
              {{ formatBytes(p.userInfo.total) }}
            </span>
            <span>到期: {{ formatExpire(p.userInfo.expire) }}</span>
          </div>
          <div class="h-1.5 w-full overflow-hidden rounded-full bg-secondary">
            <div
              class="h-full rounded-full bg-primary transition-all"
              :style="{ width: `${usagePercent(p.userInfo)}%` }"
            />
          </div>
        </div>

        <div v-else-if="p.sourceUsage?.length" class="mt-4 max-h-72 overflow-y-auto space-y-4">
          <div v-for="info in p.sourceUsage" :key="info.name" class="space-y-1.5 text-xs">
            <div class="flex items-center justify-between gap-2">
              <span class="truncate font-medium" :title="info.name">{{ info.name }}</span>
              <span class="shrink-0 text-muted-foreground">
                {{ info.expire > 0 ? formatExpire(info.expire) + ' 到期' : '未提供到期时间' }}
              </span>
            </div>
            <template v-if="info.total > 0">
              <div class="h-1.5 overflow-hidden rounded-full bg-secondary">
                <div class="h-full rounded-full bg-primary transition-all" :style="{ width: `${usagePercent(info)}%` }" />
              </div>
              <div class="flex items-center justify-between text-muted-foreground tabular-nums">
                <span>已用 {{ formatBytes(info.upload + info.download) }} / {{ formatBytes(info.total) }}</span>
                <span>{{ usagePercent(info) }}%</span>
              </div>
            </template>
          </div>
        </div>

        <!-- Real-time Update Status Feedback (pinned to bottom) -->
        <div class="mt-auto pt-4">
          <div class="border-t border-border pt-3 space-y-1.5 text-xs">
          <div class="flex items-center justify-between">
            <span v-if="updatingMap[p.id]" class="inline-flex items-center gap-1.5 text-primary font-medium">
              <Loader2 class="h-3.5 w-3.5 animate-spin" /> 正在拉取并解析...
            </span>
            <span
              v-else-if="p.lastStatus === 'success'"
              class="inline-flex items-center gap-1 text-emerald-600 dark:text-emerald-400 font-medium"
            >
              <CheckCircle2 class="h-3.5 w-3.5" />
              {{ canRefresh(p) ? '更新成功' : '导入成功' }}
              <span v-if="p.lastDurationMs" class="text-muted-foreground font-normal">({{ p.lastDurationMs }}ms)</span>
            </span>
            <span v-else-if="p.lastStatus === 'error'" class="inline-flex items-center gap-1 text-destructive font-medium">
              <AlertCircle class="h-3.5 w-3.5" /> 更新失败
            </span>
            <span v-else class="text-muted-foreground">尚未更新</span>

            <span class="text-muted-foreground">{{ formatRelativeTime(p.lastUpdated) }}</span>
          </div>

          <!-- Detailed error box if last update failed -->
          <div
            v-if="p.lastStatus === 'error' && p.lastError"
            class="rounded-md bg-destructive/10 border border-destructive/20 px-2.5 py-1.5 text-destructive break-all"
          >
            {{ p.lastError }}
          </div>
          </div>
        </div>
      </Card>
    </div>

    <!-- Right-click Context Menu -->
    <Teleport to="body">
      <div
        v-if="contextMenu.open && contextMenu.profile"
        :style="{ left: `${contextMenu.x}px`, top: `${contextMenu.y}px` }"
        class="fixed z-50 w-48 rounded-lg border border-border bg-popover p-1.5 text-popover-foreground shadow-lg"
        @click.stop
      >
        <button v-for="action in menuActions" :key="action.label" type="button"
          class="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-sm hover:bg-accent hover:text-accent-foreground cursor-pointer"
          @click="action.run(contextMenu.profile)">
          <component :is="action.icon" class="h-4 w-4" />
          {{ action.label }}
        </button>
        <div class="my-1 h-px bg-border" />
        <button
          type="button"
          class="flex w-full items-center gap-2 rounded-md px-2.5 py-1.5 text-sm text-destructive hover:bg-destructive/10 cursor-pointer"
          @click="handleDelete(contextMenu.profile)"
        >
          <Trash2 class="h-4 w-4" />
          删除配置
        </button>
      </div>
    </Teleport>

    <!-- Create / Edit Config Dialog (Compact Clash Verge style) -->
    <Dialog
      v-model:open="modalOpen"
      :title="editingId ? '编辑配置' : form.type === 'remote' ? '添加订阅' : '添加节点'"
      class="max-w-xl"
    >
      <div class="space-y-3.5">
        <!-- Row 1: Type + Name -->
        <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div class="space-y-1">
            <label class="text-xs font-medium text-muted-foreground">类型</label>
            <div class="relative">
              <select
                :value="form.type"
                @change="handleTypeChange(($event.target as HTMLSelectElement).value as 'remote' | 'local')"
                class="w-full appearance-none rounded-lg border border-input bg-background py-[7px] pl-3 pr-8 text-sm leading-5 focus:outline-none focus:ring-2 focus:ring-ring"
              >
                <option value="remote">订阅</option>
                <option value="local">节点</option>
              </select>
              <ChevronDown class="pointer-events-none absolute right-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
            </div>
          </div>
          <div class="space-y-1">
            <label class="text-xs font-medium text-muted-foreground">名称</label>
            <input
              ref="nameInputRef"
              v-model="form.name"
              type="text"
              placeholder="请输入配置名称"
              :aria-invalid="!!formErrors.name"
              :class="cn(
                'flex h-9 w-full rounded-lg border bg-background px-3 text-sm focus:outline-none focus:ring-2',
                formErrors.name
                  ? 'border-destructive ring-2 ring-destructive/20 focus:ring-destructive/40'
                  : 'border-input focus:ring-ring'
              )"
              @input="formErrors.name = ''"
            />
            <p v-if="formErrors.name" class="text-xs text-destructive">{{ formErrors.name }}</p>
          </div>
        </div>

        <div :class="form.type === 'remote' ? 'space-y-1' : 'space-y-2'">
          <label for="profile-source" class="text-xs font-medium text-muted-foreground">{{ sourceLabel }}</label>
          <textarea id="profile-source" :key="sourceKey" ref="sourceInput" v-model="form[sourceKey]" rows="5"
            :placeholder="'请粘贴' + sourceLabel + '，每行一个或使用 | 分隔'"
            :aria-invalid="!!formErrors[sourceKey]"
            :class="cn('w-full rounded-lg border bg-background font-mono focus:outline-none focus:ring-2',
              form.type === 'remote' ? 'px-3 py-2 text-sm resize-y' : 'p-3 text-xs',
              formErrors[sourceKey] ? 'border-destructive ring-2 ring-destructive/20 focus:ring-destructive/40' : 'border-input focus:ring-ring')"
            @input="formErrors[sourceKey] = ''" />
          <p v-if="formErrors[sourceKey]" class="text-xs text-destructive">{{ formErrors[sourceKey] }}</p>
          <p v-else-if="form.type === 'remote'" class="text-xs text-muted-foreground">{{ fixedOnly ? '仅包含固定节点，无需更新' : '支持多订阅聚合，可混合添加节点链接' }}</p>
          <p v-else class="text-xs text-muted-foreground">支持 VLESS、VMess、Trojan、SS、Hysteria2、TUIC、SOCKS5、HTTP(S)</p>
        </div>
        <div class="space-y-2">
          <Button variant="outline" size="sm" :disabled="previewing || !previewInput.trim()" @click="handlePreview">
            <Loader2 v-if="previewing" class="h-3.5 w-3.5 animate-spin" />
            {{ previewing ? '正在解析…' : '解析预览' }}
          </Button>
          <!-- Live preview box -->
          <div v-if="previewResult" class="rounded-lg border border-border bg-muted/40 p-2.5 text-xs space-y-2">
            <div v-if="previewResult.ok" class="font-medium text-emerald-600 dark:text-emerald-400">
              解析成功 · 格式：{{ formatLabel(previewResult.format) }} · 共 {{ previewResult.nodeCount }} 个节点
            </div>
            <div v-else class="text-destructive font-medium">
              {{ previewResult.error }}
            </div>
            <div v-if="previewResult.nodes?.length" class="flex flex-wrap gap-1.5 max-h-24 overflow-y-auto">
              <Badge v-for="(n, idx) in previewResult.nodes.slice(0, 20)" :key="idx" variant="secondary">
                <span class="uppercase text-[10px] opacity-70">{{ n.type }}</span>
                {{ n.name }}
              </Badge>
              <Badge v-if="previewResult.nodes.length > 20" variant="outline">
                +{{ previewResult.nodes.length - 20 }} 个更多...
              </Badge>
            </div>
            <div v-if="previewResult.warnings?.length" class="text-amber-600 dark:text-amber-400">
              {{ previewResult.warnings.join('；') }}
            </div>
          </div>
        </div>

        <!-- Local template toggle & template selector -->
        <div class="rounded-lg border border-border px-3.5 py-2.5 space-y-2.5">
          <div class="flex items-center justify-between gap-3">
            <div>
              <div class="text-sm font-medium">本地分流模板</div>
              <div v-if="aggregate" class="text-xs text-muted-foreground">多来源或固定节点需使用本地分流模板</div>
              <div v-else-if="!templateEnabled && form.type === 'remote'" class="text-xs text-muted-foreground">使用订阅自带的分流规则</div>
            </div>
            <Switch :model-value="templateEnabled" :disabled="aggregate" aria-label="本地分流模板" @update:model-value="form.useTemplate = $event" />
          </div>

          <div v-if="templateEnabled" class="grid gap-2 sm:grid-cols-2 pt-0.5">
            <button
              v-for="opt in TEMPLATE_OPTIONS"
              :key="opt.value"
              type="button"
              @click="form.template = opt.value"
              :class="
                cn(
                  'rounded-lg border p-2.5 text-left transition-all cursor-pointer',
                  form.template === opt.value
                    ? 'border-primary bg-primary/5 ring-1 ring-primary/30'
                    : 'border-border hover:border-primary/40'
                )
              "
            >
              <div class="text-sm font-medium">{{ opt.label }}</div>
              <div class="text-xs text-muted-foreground mt-0.5 leading-relaxed">{{ opt.desc }}</div>
            </button>
          </div>
        </div>

        <div v-if="form.type === 'remote' && !fixedOnly" class="rounded-lg border border-border px-3.5 py-2.5 space-y-2">
          <div class="flex items-center justify-between">
            <span class="text-sm font-medium">自动更新</span>
            <Switch aria-label="自动更新" :model-value="form.autoUpdate" @update:model-value="toggleAutoUpdate" />
          </div>
          <label v-if="form.autoUpdate" class="flex items-center gap-2 text-xs text-muted-foreground">
            更新间隔
            <input v-model.number="form.updateInterval" type="number" min="0" max="43200"
              class="ml-auto h-8 w-24 rounded-lg border border-input bg-background px-2 text-foreground"
              @change="toggleAutoUpdate(form.updateInterval > 0)" />
            分钟
          </label>
        </div>

        <div class="rounded-lg border border-border overflow-hidden">
          <button
            type="button"
            @click="showAdvanced = !showAdvanced"
            class="flex w-full items-center justify-between px-3.5 py-2.5 text-xs hover:bg-muted/40 transition-colors cursor-pointer"
          >
            <span class="inline-flex items-center gap-1.5 font-medium text-foreground">
              <SlidersHorizontal class="h-3.5 w-3.5 text-muted-foreground" />
              高级设置
            </span>
            <span class="inline-flex items-center gap-1.5 text-muted-foreground">
              <component :is="showAdvanced ? ChevronDown : ChevronRight" class="h-3.5 w-3.5" />
            </span>
          </button>

          <div v-if="showAdvanced" class="border-t border-border bg-muted/20 p-3.5 space-y-3">
            <div class="grid gap-3 sm:grid-cols-2">
              <div class="space-y-1">
                <label class="text-xs font-medium text-muted-foreground">配置描述</label>
                <input
                  v-model="form.description"
                  type="text"
                  placeholder="可选备注信息"
                  class="flex h-9 w-full rounded-lg border border-input bg-background px-3 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
                />
              </div>
              <div class="space-y-1">
                <label class="text-xs font-medium text-muted-foreground">节点名前缀</label>
                <input
                  v-model="form.prefix"
                  type="text"
                  placeholder="例如：[主] "
                  class="flex h-9 w-full rounded-lg border border-input bg-background px-3 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
                />
              </div>
            </div>
            <div v-if="form.type === 'remote' && !fixedOnly" class="grid gap-3 sm:grid-cols-3">
              <div class="space-y-1 sm:col-span-2">
                <label class="text-xs font-medium text-muted-foreground">请求标识（User-Agent）</label>
                <input
                  v-model="form.userAgent"
                  type="text"
                  placeholder="留空默认 clash-verge/v2.2.0 mihomo"
                  class="flex h-9 w-full rounded-lg border border-input bg-background px-3 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
                />
              </div>

              <div class="space-y-1 sm:col-span-1">
                <label class="text-xs font-medium text-muted-foreground">HTTP 请求超时</label>
                <div class="relative">
                  <input
                    v-model.number="form.httpTimeout"
                    type="number"
                    min="1"
                    max="300"
                    placeholder="25"
                    class="flex h-9 w-full rounded-lg border border-input bg-background pl-3 pr-8 text-sm focus:outline-none focus:ring-2 focus:ring-ring"
                  />
                  <span class="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">
                    秒
                  </span>
                </div>
              </div>
            </div>

            <!-- Network settings -->
            <div v-if="form.type === 'remote' && !fixedOnly" class="grid gap-x-5 gap-y-2.5 sm:grid-cols-2 pt-1">
              <div v-for="(label, key) in networkOptions" :key="key" class="flex items-center justify-between">
                <span class="text-xs">{{ label }}</span>
                <Switch v-model="form[key]" :aria-label="label" />
              </div>
            </div>
          </div>
        </div>

        <div v-if="!editingId" class="flex items-center justify-between px-1 text-sm">
          导入后立即启用
          <Switch aria-label="导入后立即启用" v-model="form.activate" />
        </div>
        <div class="flex justify-end gap-2 pt-1 max-md:sticky max-md:-bottom-4 max-md:bg-card max-md:py-3 max-md:[&>button]:h-10">
          <Button variant="outline" @click="modalOpen = false">取消</Button>
          <Button :disabled="submitting" @click="handleSubmit">
            <Loader2 v-if="submitting" class="h-4 w-4 animate-spin" />
            {{ editingId ? '保存' : '确认添加' }}
          </Button>
        </div>
      </div>
    </Dialog>

    <RuleEditor v-if="editingRules" :profile="editingRules" @close="editingRules = null" @saved="rulesSaved" />
    <Dialog
      v-model:open="fileEditorOpen"
      :title="fileEditorProfile ? `编辑文件 - ${fileEditorProfile.name}` : '编辑文件'"
      description="可编辑节点、策略组和规则。端口、模式、TUN 等运行参数请在设置页修改。更新订阅会刷新节点，保留手改的分组和规则。"
      :class="fileEditorFullscreen ? 'w-[95vw] max-w-[95vw] max-h-[94vh] overflow-hidden' : 'max-w-2xl overflow-hidden'"
    >
      <div v-if="fileLoading" class="py-12 text-center text-sm">正在加载配置…</div>
      <p v-else-if="!fileRevision" class="text-sm text-destructive">{{ fileEditorError }}</p>
      <div v-else class="space-y-3">
        <div :class="fileEditorError ? 'rounded-lg ring-2 ring-destructive/40' : ''">
          <YamlEditor
            v-model="fileEditorContent"
            v-model:fullscreen="fileEditorFullscreen"
            height-class="h-[440px]"
            @update:model-value="fileEditorError = ''"
          />
        </div>
        <p v-if="fileEditorError" class="text-xs text-destructive">{{ fileEditorError }}</p>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <span class="hidden md:inline text-xs text-muted-foreground">
            回车自动缩进和续写列表 · Tab 缩进
          </span>
          <div class="flex items-center gap-2">
            <Button variant="outline" @click="fileEditorOpen = false">取消</Button>
            <Button :disabled="fileEditorSaving" @click="handleSaveFile">
              <Loader2 v-if="fileEditorSaving" class="h-4 w-4 animate-spin" />
              <Save v-else class="h-4 w-4" />
              保存并应用
            </Button>
          </div>
        </div>
      </div>
    </Dialog>

    <!-- YAML Preview Dialog -->
    <Dialog
      v-model:open="yamlOpen"
      :title="yamlTitle"
      :class="yamlFullscreen ? 'w-[95vw] max-w-[95vw] max-h-[94vh] overflow-hidden' : 'max-w-2xl overflow-hidden'"
    >
      <div v-if="yamlLoading" class="py-12 flex items-center justify-center text-muted-foreground gap-2">
        <Loader2 class="h-5 w-5 animate-spin" /> 正在生成 YAML...
      </div>
      <YamlEditor
        v-else
        :model-value="yamlContent"
        v-model:fullscreen="yamlFullscreen"
        readonly
        height-class="h-[460px]"
      />
    </Dialog>
  </div>
</template>
