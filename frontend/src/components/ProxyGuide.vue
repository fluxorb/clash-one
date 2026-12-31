<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import ProxyGuideTip from './ProxyGuideTip.vue'

const props = defineProps<{ step: 1 | 2 | 3; needsAddress?: boolean }>()
defineEmits<{ back: []; next: []; skip: [] }>()
const anchor = ref<DOMRect>()
const bubble = ref<HTMLElement>()
const left = ref(0)
const top = ref(0)
let target: HTMLElement | null
let observer: ResizeObserver | undefined
const blocked: HTMLElement[] = []

function position() {
  if (!target || !bubble.value) return
  const rect = target.getBoundingClientRect()
  anchor.value = rect
  const { offsetWidth: width, offsetHeight: height } = bubble.value
  const right = props.step === 1 && rect.right + width + 32 < innerWidth
  const x = right ? rect.right + 18 : rect.left - 4
  const below = innerHeight - rect.bottom
  const y = right ? rect.top - 10 : below >= height + 24 || below >= rect.top ? rect.bottom + 16 : rect.top - height - 16
  left.value = Math.max(12, Math.min(innerWidth - width - 12, x))
  top.value = Math.max(8, Math.min(innerHeight - height - 8, y))
}
function reveal() {
  target?.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' })
  position()
}

onMounted(() => {
  target = document.querySelector<HTMLElement>('[data-guide-target="' + props.step + '"]')
  if (!target || !bubble.value) return
  // Keep the real menu or username button interactive, including keyboard activation.
  for (let node: HTMLElement | null = target; node?.parentElement && node.parentElement !== document.body; node = node.parentElement) {
    for (const other of Array.from(node.parentElement.children)) {
      if (other !== node && other instanceof HTMLElement && !other.inert) {
        other.inert = true
        blocked.push(other)
      }
    }
  }
  reveal()
  nextTick(() => {
    const focus = props.step === 2 ? bubble.value?.querySelector<HTMLElement>('[data-guide-next]') : target
    focus?.focus({ preventScroll: true })
  })
  observer = new ResizeObserver(position)
  observer.observe(target)
  observer.observe(bubble.value)
  window.addEventListener('resize', reveal)
  document.addEventListener('scroll', position, true)
  document.addEventListener('animationend', position, true)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  for (const el of blocked) el.inert = false
  window.removeEventListener('resize', reveal)
  document.removeEventListener('scroll', position, true)
  document.removeEventListener('animationend', position, true)
})
</script>

<template>
  <Teleport to="body">
    <div v-if="anchor" class="pointer-events-none fixed z-[90] rounded-lg border-2 border-primary"
      :style="{ top: anchor.top - 5 + 'px', left: anchor.left - 5 + 'px', width: anchor.width + 10 + 'px', height: anchor.height + 10 + 'px', borderColor: 'var(--primary)', boxShadow: '0 0 0 200vmax rgb(0 0 0 / 60%)' }" />
    <div ref="bubble" class="fixed z-[91] w-80 max-w-[calc(100vw-24px)] max-h-[calc(100dvh-16px)] overflow-y-auto rounded-xl"
      :style="{ top: top + 'px', left: left + 'px', visibility: anchor ? 'visible' : 'hidden' }">
      <ProxyGuideTip :step="step" :needs-address="needsAddress" @skip="$emit('skip')" @back="$emit('back')" @next="$emit('next')" />
    </div>
  </Teleport>
</template>
