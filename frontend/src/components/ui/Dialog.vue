<script setup lang="ts">
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle } from 'reka-ui'
import { X } from 'lucide-vue-next'
import { cn } from '@/lib/utils'

const open = defineModel<boolean>('open', { default: false })
const props = defineProps<{ title?: string; description?: string; class?: string }>()
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="fixed inset-0 z-50 bg-black/50 backdrop-blur-[2px] data-[state=open]:animate-in data-[state=closed]:animate-out" />
      <DialogContent
        :class="
          cn(
            'fixed left-1/2 top-1/2 z-50 w-[94vw] max-w-2xl -translate-x-1/2 -translate-y-1/2 rounded-xl border border-border bg-card p-6 text-card-foreground shadow-xl max-h-[88vh] overflow-y-auto focus:outline-none',
            props.class
          )
        "
      >
        <div class="flex items-start justify-between gap-4 mb-4">
          <div>
            <DialogTitle v-if="title" class="text-lg font-semibold leading-none tracking-tight">
              {{ title }}
            </DialogTitle>
            <p v-if="description" class="text-sm text-muted-foreground mt-1.5">{{ description }}</p>
          </div>
          <DialogClose class="rounded-md p-1 text-muted-foreground hover:bg-accent hover:text-foreground transition-colors cursor-pointer">
            <X class="h-4 w-4" />
          </DialogClose>
        </div>
        <slot />
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
