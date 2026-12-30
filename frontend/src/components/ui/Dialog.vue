<script setup lang="ts">
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { X } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

function preventMobileKeyboard(event: Event) {
  if (matchMedia('(width < 48rem)').matches) event.preventDefault()
}

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ title?: string; description?: string; class?: string; guided?: boolean }>()
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="dialog-overlay fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px]" />
      <DialogContent
        @open-auto-focus="preventMobileKeyboard"
        @escape-key-down="event => { if (guided) event.preventDefault() }"
        @interact-outside="event => { if (guided) event.preventDefault() }"
        :class="
          cn(
            'dialog-content fixed left-1/2 top-1/2 z-50 w-[94vw] max-w-2xl -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-xl max-h-[88vh] overflow-y-auto focus:outline-none',
            guided && 'max-w-xl p-4 sm:p-5',
            props.class
          )
        "
      >
        <div class="flex items-start justify-between gap-4 mb-4 max-md:py-3 max-md:mb-1" :class="!guided && 'max-md:sticky max-md:top-0 max-md:z-10 max-md:bg-card'">
          <div class="min-w-0 [overflow-wrap:anywhere]">
            <DialogTitle v-if="title" class="text-lg font-semibold leading-none tracking-tight">
              {{ title }}
            </DialogTitle>
            <p v-if="description" class="text-sm text-muted-foreground mt-1.5">{{ description }}</p>
          </div>
          <DialogClose v-if="!guided" aria-label="关闭" class="shrink-0 max-md:-my-2 max-md:p-3 rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors cursor-pointer">
            <X class="h-4 w-4" />
          </DialogClose>
        </div>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
