<script setup lang="ts">
import { levels } from '@/lib/monitor'
const level = defineModel<string>({ required: true })
</script>

<template>
  <select v-model="level" aria-label="日志级别"
    class="h-8 max-md:h-10 rounded-lg border border-input bg-background px-2 text-xs font-medium focus:ring-2 focus:ring-ring">
    <option v-for="item in levels" :key="item" :value="item">{{ item.toUpperCase() }}</option>
  </select>
</template>
