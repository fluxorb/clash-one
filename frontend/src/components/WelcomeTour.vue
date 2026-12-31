<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { X } from 'lucide-vue-next'
import Button from './ui/Button.vue'

const props = defineProps<{ step: number; configured: boolean }>()
const emit = defineEmits<{ move: [step: number]; exit: [start: boolean] }>()
const steps = [
  ['nav-profiles', '从配置管理开始', '欢迎使用 Clash One。在这里添加订阅或节点，也可以更新订阅、切换配置。'],
  ['import', '添加订阅或节点', '有订阅地址，点「添加订阅」。有节点链接，点「添加节点」。想立即使用，添加时打开「导入后立即启用」。'],
  ['nav-proxies', '选择代理节点', '启用配置后，进入「代理」。在可手动选择的分组里点「测速」，再点击节点切换出口。'],
  ['docker', '让其他容器使用代理', '开启局域网访问后，可直接复制下方的环境变量。没有可用地址时再填写宿主机 IP。若 Docker 对外端口不同，可自定义映射端口。'],
  ['check', '检查代理是否可用', '在总览右上角打开「代理自检」，点「开始检测」。自检从容器内部发起，NAS 端口映射还需从客户端验证。'],
]
const step = steps[props.step - 1]
const anchor = ref<DOMRect>()
const kind = ref(step[0])
const text = computed(() => {
  if (kind.value === 'users') return ['使用代理账号', '到「代理用户」点击用户名查看连接参数和 Docker 环境变量。优先使用手动保存的地址，否则自动使用当前访问的局域网 IP。']
  if (kind.value === 'legacy') return ['检查代理认证', '当前代理认证由配置文件管理。请按现有配置填写账号和密码，连接前核对 NAS 地址和端口。']
  if (kind.value === 'nav-settings') return ['设置代理与网络', '在设置中确认局域网访问、混合代理端口和代理用户认证，再配置其他容器。']
  return [step[1], step[2]]
})
const dialog = ref<HTMLDialogElement>()
const bubble = ref<HTMLElement>()
const location = ref({ left: '12px', top: '12px' })
const arrow = ref({ left: '0px', top: '0px' })
let target: HTMLElement | null = null
let resize: ResizeObserver | undefined
let mutations: MutationObserver | undefined
const px = (n: number) => Math.round(n) + 'px'
const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(v, hi))

function position() {
  if (!target || !bubble.value) return
  const r = target.getBoundingClientRect()
  anchor.value = r
  const w = bubble.value.offsetWidth, h = bubble.value.offsetHeight
  const side = kind.value.startsWith('nav-') && r.right + w + 32 < innerWidth && innerWidth >= 768
  const below = innerHeight - r.bottom >= h + 30 || innerHeight - r.bottom >= r.top
  const x = clamp(side ? r.right + 18 : r.left + (r.width - w) / 2, 12, innerWidth - w - 12)
  const y = clamp(side ? r.top - 16 : below ? r.bottom + 18 : r.top - h - 18, 10, innerHeight - h - 10)
  location.value = { left: px(x), top: px(y) }
  arrow.value = {
    left: px(side ? -6 : clamp(r.left + r.width / 2 - x - 6, 16, w - 28)),
    top: px(side ? clamp(r.top + r.height / 2 - y - 6, 16, h - 28) : below ? -6 : h - 6),
  }
}

function reveal() {
  if (!target) return
  target.scrollIntoView({ block: props.step === 4 ? 'end' : 'nearest', inline: 'center', behavior: 'instant' })
  position()
}

function locate() {
  const selector = props.step === 4 ? '[data-tour="docker"],[data-tour="users"],[data-tour="legacy"]'
    : '[data-tour="' + step[0] + '"]'
  const found = document.querySelector<HTMLElement>(selector) ||
    document.querySelector<HTMLElement>(props.step === 4 ? '[data-tour="nav-settings"]' : '[data-tour="nav-overview"]')
  if (!found || found === target) return
  if (target) resize?.unobserve(target)
  target = found
  kind.value = found.dataset.tour || step[0]
  resize?.observe(found)
  nextTick(reveal)
}

onMounted(() => {
  dialog.value?.showModal()
  resize = new ResizeObserver(position)
  resize.observe(bubble.value!)
  locate()
  // The Docker card only mounts after the settings request finishes.
  if (props.step === 4) {
    mutations = new MutationObserver(locate)
    mutations.observe(document.querySelector('main')!, { childList: true, subtree: true })
  }
  window.addEventListener('resize', reveal)
  document.addEventListener('scroll', position, true)
  document.addEventListener('animationend', position, true)
})
onBeforeUnmount(() => {
  mutations?.disconnect()
  resize?.disconnect()
  window.removeEventListener('resize', reveal)
  document.removeEventListener('scroll', position, true)
  document.removeEventListener('animationend', position, true)
  dialog.value?.close()
  target = null
})
</script>

<template>
  <dialog ref="dialog" aria-labelledby="welcome-title" aria-describedby="welcome-copy"
    class="fixed inset-0 m-0 h-dvh max-h-none w-full max-w-none overflow-hidden border-0 bg-transparent p-0 text-foreground backdrop:bg-transparent"
    @cancel.prevent="emit('exit', false)" @keydown.ctrl.s.prevent.stop @keydown.meta.s.prevent.stop>
    <div v-if="anchor" class="absolute rounded-xl border-2 shadow-[0_0_0_200vmax_rgb(6_13_25/55%)] dark:shadow-[0_0_0_200vmax_rgb(0_0_0/65%)]"
      :style="{ borderColor: 'var(--primary)', top: px(anchor.top - 4), left: px(anchor.left - 4), width: px(anchor.width + 8), height: px(anchor.height + 8) }" />
    <section ref="bubble" :style="location" class="absolute w-96 max-w-[calc(100vw-24px)] rounded-xl bg-card shadow-2xl ring-1 ring-border">
      <i v-if="anchor" class="absolute size-3 rotate-45 bg-card" :style="arrow" />
      <div class="relative max-h-[calc(100dvh-20px)] overflow-auto p-4 sm:p-5">
        <div class="flex items-center justify-between gap-2">
          <h2 id="welcome-title" class="font-semibold">{{ text[0] }}</h2>
          <button type="button" class="-m-2 cursor-pointer rounded-lg p-2 text-muted-foreground hover:text-foreground"
            aria-label="关闭新手引导" @click="emit('exit', false)"><X class="size-4" /></button>
        </div>
        <p id="welcome-copy" class="mt-2 text-sm leading-6 text-muted-foreground">{{ text[1] }}</p>
        <div class="mt-5 flex flex-wrap items-center gap-2">
          <span class="mr-auto text-xs tabular-nums text-muted-foreground">{{ props.step }} / {{ steps.length }}</span>
          <Button v-if="props.step < steps.length" size="sm" variant="ghost" @click="emit('exit', false)">跳过</Button>
          <Button v-if="props.step > 1" size="sm" variant="outline" @click="emit('move', props.step - 1)">上一步</Button>
          <Button v-if="props.step < steps.length" autofocus size="sm" @click="emit('move', props.step + 1)">下一步</Button>
          <Button v-else autofocus size="sm" @click="emit('exit', !configured)">{{ configured ? '完成' : '去配置管理' }}</Button>
        </div>
      </div>
    </section>
  </dialog>
</template>
