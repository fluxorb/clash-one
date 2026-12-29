<script setup lang="ts">
import { Search, X } from 'lucide-vue-next'
const search = defineModel<string>({ required: true })
defineProps<{ placeholder: string; wide?: boolean }>()
</script>

<template>
  <div class="relative">
    <Search class="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground" />
    <input v-model="search" type="text" :placeholder="placeholder" :aria-label="placeholder"
      :class="wide ? 'w-56' : 'w-44'"
      class="h-8 max-md:h-10 max-md:w-full max-md:min-w-0 rounded-lg border border-input bg-background pl-8 pr-7 text-xs focus:outline-none focus:ring-2 focus:ring-ring" />
    <button v-if="search" type="button" aria-label="清空搜索" @click="search = ''"
      class="absolute right-2 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground cursor-pointer">
      <X class="size-3.5" />
    </button>
  </div>
</template>
