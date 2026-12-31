<script setup lang="ts">
import { ref } from 'vue'
import { Stethoscope } from 'lucide-vue-next'
import Button from './ui/Button.vue'
import Dialog from './ui/Dialog.vue'
import ProxyCheck from './ProxyCheck.vue'

defineProps<{ label: string; disabled?: boolean }>()
const open = ref(false)
</script>

<template>
  <div>
    <Button variant="outline" size="sm" class="rounded-full px-3.5" :disabled="disabled"
      aria-haspopup="dialog" :aria-expanded="open" @click="open = true">
      <Stethoscope class="size-4 text-primary" />{{ label }}
    </Button>
    <Dialog v-model:open="open" :title="label" class="max-w-lg">
      <ProxyCheck v-if="open" />
    </Dialog>
  </div>
</template>
