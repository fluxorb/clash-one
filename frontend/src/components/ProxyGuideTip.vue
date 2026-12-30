<script setup lang="ts">
import { MousePointerClick } from 'lucide-vue-next'
import Button from './ui/Button.vue'

const tips = {
  1: ['代理用户管理', '代理用户认证已开启。你可以为不同的应用创建独立账号，分别管理代理权限和流量。', '点击「代理用户」'],
  2: ['代理服务器地址', '其他应用通过这个地址连接 Clash One。如果 NAS 的 IP 或映射端口变了，可以在这里修改。'],
  3: ['查看代理用户', '这里可以查看每个用户的活跃连接和流量用量。点击用户名，查看该用户的连接配置和流量统计。', '点击高亮的用户名'],
  4: ['基础连接参数', '如果应用有独立的输入框，请分别填写代理服务器、用户名和密码。点击右侧图标即可复制对应内容。'],
  5: ['完整代理地址', '如果应用只有一个代理地址输入框，请按应用支持的协议，复制 HTTP 或 SOCKS5 完整地址。地址中已包含用户名和密码。'],
  6: ['Docker 容器环境变量', '如果容器支持代理环境变量，请分别添加这里的变量名和变量值。保存配置，重新创建容器后生效。'],
  traffic: ['查看用户流量', '配置好代理后，点击「流量统计」查看这个用户的网络使用情况。', '点击「流量统计」'],
  7: ['流量统计', '这里可以查看该用户的上传、下载、总流量，以及访问过的域名和目标 IP。你可以按时间查询或搜索访问记录。'],
}
defineProps<{ step: keyof typeof tips }>()
defineEmits<{ back: []; next: [] }>()
</script>

<template>
  <section id="proxy-guide" :data-step="step" aria-live="polite" aria-atomic="true"
    class="rounded-xl border border-border bg-card p-4 text-sm text-card-foreground shadow-xl">
    <div class="flex items-center justify-between gap-2">
      <strong>{{ tips[step][0] }}</strong>
      <span class="shrink-0 text-xs font-semibold text-primary">{{ step === 'traffic' ? 6 : step }} / 7</span>
    </div>
    <p class="mt-2 leading-5 text-muted-foreground">{{ tips[step][1] }}</p>
    <div class="mt-3 flex flex-wrap items-center justify-end gap-2">
      <Button v-if="step !== 1" class="mr-auto" variant="outline" @click="$emit('back')">上一步</Button>
      <span v-if="tips[step][2]" class="flex items-center gap-1 text-sm font-medium text-primary">
        <MousePointerClick class="size-4" />{{ tips[step][2] }}
      </span>
      <Button v-else data-guide-next @click="$emit('next')">{{ step === 7 ? '完成引导' : '下一步' }}</Button>
    </div>
  </section>
</template>
