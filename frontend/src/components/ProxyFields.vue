<script setup lang="ts">
import { ref } from 'vue'
import { Check, Copy } from 'lucide-vue-next'
import { copyText } from '@/lib/clipboard'
import { toast } from '@/lib/toast'

const props = defineProps<{ rows: Record<string, string>; copyNames?: boolean; guided?: boolean }>()
const copied = ref('')
const failed = ref(false)

async function copy(label: string, text: string) {
  copied.value = ''
  failed.value = false
  try {
    await copyText(text)
    if (props.guided) copied.value = label
    else toast.success('已复制' + label)
  } catch {
    if (props.guided) failed.value = true
    else toast.error('复制失败，请手动选中复制')
  }
}
</script>

<template>
  <div class="divide-y divide-border rounded-lg border border-border bg-muted/20 px-3">
    <div v-for="(value, name) in rows" :key="name" class="grid items-center gap-x-4 py-1 sm:grid-cols-[9rem_minmax(0,1fr)]">
      <div class="flex items-center justify-between gap-1 text-xs">
        <span class="select-text">{{ name }}</span>
        <button v-if="copyNames" class="p-2 text-muted-foreground hover:text-primary"
          :aria-label="'复制 ' + name + ' 变量名'" title="复制变量名" @click="copy(name + ' 变量名', name)">
          <Check v-if="copied === name + ' 变量名'" class="size-4 text-emerald-600" /><Copy v-else class="size-4" />
        </button>
      </div>
      <div class="flex min-w-0 items-center justify-between gap-2">
        <code class="select-text break-all text-xs">{{ value }}</code>
        <button class="shrink-0 p-2 text-muted-foreground hover:text-primary" :aria-label="'复制 ' + name + ' 变量值'"
          title="复制内容" @click="copy(name, value)">
          <Check v-if="copied === name" class="size-4 text-emerald-600" /><Copy v-else class="size-4" />
        </button>
      </div>
    </div>
  </div>
  <p v-if="guided" role="status" :class="failed ? 'mt-1 text-xs text-destructive' : 'sr-only'">
    {{ failed ? '复制失败，请手动选中复制' : copied ? '已复制' + copied : '' }}
  </p>
</template>
