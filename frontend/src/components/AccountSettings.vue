<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { UserRound } from 'lucide-vue-next'
import { api } from '@/lib/api'
import { toast } from '@/lib/toast'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Dialog from '@/components/ui/Dialog.vue'

const username = ref('')
const days = ref(7)
const draft = ref('')
const duration = ref(7)
const current = ref('')
const password = ref('')
const confirm = ref('')
const revoke = ref(false)
const opened = ref(false)
const busy = ref(false)
const failure = ref('')

onMounted(async () => {
  try {
    const data = await api.authStatus()
    if (!data.authenticated) window.dispatchEvent(new Event('session-expired'))
    username.value = data.username || ''
    days.value = data.days || 7
  } catch { toast.error('读取账号信息失败') }
})
function show(others: boolean) {
  revoke.value = others
  current.value = password.value = confirm.value = failure.value = ''
  draft.value = username.value
  duration.value = days.value
  opened.value = true
}
async function save() {
  if (busy.value) return
  if (!revoke.value && password.value !== confirm.value) {
    failure.value = '两次输入的新密码不一致'
    return
  }
  busy.value = true
  try {
    if (revoke.value) {
      await api.revoke(current.value)
      toast.success('其他设备已退出登录')
    } else {
      await api.account({ username: draft.value, days: duration.value, current: current.value, password: password.value })
      username.value = draft.value
      days.value = duration.value
      toast.success('账号设置已保存，其他设备已退出登录')
    }
    opened.value = false
    current.value = password.value = confirm.value = ''
  } catch (e: any) { failure.value = e.message }
  finally { busy.value = false }
}
</script>

<template>
  <Card class="flex flex-wrap items-center justify-between gap-4 p-5">
    <div>
      <h2 class="flex items-center gap-2 font-semibold"><UserRound class="size-4 text-primary" />账号与安全</h2>
      <p class="mt-1 break-all text-xs text-muted-foreground">管理员 {{ username }} · 登录有效期 {{ days }} 天</p>
    </div>
    <div class="flex flex-wrap gap-2">
      <Button size="sm" variant="outline" :disabled="!username" @click="show(true)">退出其他设备</Button>
      <Button size="sm" variant="outline" :disabled="!username" @click="show(false)">修改账号和密码</Button>
    </div>
  </Card>
  <Dialog :open="opened" :title="revoke ? '退出其他设备' : '修改账号和密码'" class="max-w-md" @update:open="v => { if (!busy) opened = v }">
    <form class="space-y-4 text-sm" @submit.prevent="save">
      <p class="text-xs text-muted-foreground">验证当前密码后，其他设备需要重新登录。</p>
      <label v-if="!revoke">用户名<input v-model.trim="draft" required maxlength="48" autocomplete="username" /></label>
      <label>当前密码<input v-model="current" type="password" required autocomplete="current-password" /></label>
      <template v-if="!revoke">
        <label>新密码<input v-model="password" type="password" autocomplete="new-password" placeholder="至少 8 个字符，留空保持原密码" /></label>
        <label>确认新密码<input v-model="confirm" type="password" autocomplete="new-password" :required="!!password" /></label>
        <label>登录有效期<select v-model.number="duration"><option v-for="n in [1,7,30]" :key="n" :value="n">{{ n }} 天</option></select></label>
      </template>
      <p v-if="failure" role="alert" class="text-destructive">{{ failure }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" :disabled="busy" @click="opened = false">取消</Button>
        <Button type="submit" :disabled="busy">{{ revoke ? '确认退出' : '保存账号设置' }}</Button>
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
label { display: grid; gap: 6px; }
input, select { width: 100%; padding: 9px 12px; border: 1px solid var(--input); border-radius: 8px; background: var(--background); }
</style>
