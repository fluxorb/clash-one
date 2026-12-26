<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { UserRound } from 'lucide-vue-next'
import { api } from '@/lib/api'
import { toast } from '@/lib/toast'
import Card from '@/components/ui/Card.vue'
import Button from '@/components/ui/Button.vue'
import Dialog from '@/components/ui/Dialog.vue'

const username = ref('')
const draft = ref('')
const current = ref('')
const password = ref('')
const confirm = ref('')
const opened = ref(false)
const busy = ref(false)
const failure = ref('')
const fieldErrors = reactive({
  draft: '',
  current: '',
  password: '',
  confirm: '',
})

function clearErrors() {
  fieldErrors.draft = ''
  fieldErrors.current = ''
  fieldErrors.password = ''
  fieldErrors.confirm = ''
  failure.value = ''
}

onMounted(async () => {
  try {
    const data = await api.authStatus()
    if (!data.authenticated) window.dispatchEvent(new Event('session-expired'))
    username.value = data.username || ''
  } catch { toast.error('读取账号信息失败') }
})
function show() {
  current.value = password.value = confirm.value = ''
  draft.value = username.value
  clearErrors()
  opened.value = true
}
async function save() {
  if (busy.value) return
  clearErrors()
  let hasError = false
  if (!draft.value.trim()) {
    fieldErrors.draft = '请输入用户名'
    hasError = true
  }
  if (!current.value) {
    fieldErrors.current = '请输入当前密码'
    hasError = true
  }
  if (password.value && password.value.trim().length < 8) {
    fieldErrors.password = '新密码至少 8 个字符'
    hasError = true
  }
  if (password.value && confirm.value !== password.value) {
    fieldErrors.confirm = confirm.value ? '两次输入的新密码不一致' : '请再次输入新密码'
    hasError = true
  }
  if (hasError) return

  busy.value = true
  try {
    await api.account({ username: draft.value.trim(), current: current.value, password: password.value })
    username.value = draft.value.trim()
    toast.success('账号和密码已更新')
    opened.value = false
    current.value = password.value = confirm.value = ''
  } catch (e: any) { failure.value = e.message }
  finally { busy.value = false }
}
</script>

<template>
  <Card class="flex flex-wrap items-center justify-between gap-4 p-5">
    <div>
      <h2 class="flex items-center gap-2 font-semibold text-base"><UserRound class="size-4 text-primary" />账号与密码</h2>
      <p class="mt-1 break-all text-xs text-muted-foreground">当前管理员：{{ username || '—' }}</p>
    </div>
    <Button size="sm" :disabled="!username" @click="show">修改账号和密码</Button>
  </Card>
  <Dialog :open="opened" title="修改账号和密码" class="max-w-md" @update:open="v => { if (!busy) opened = v }">
    <form class="space-y-4 text-sm" novalidate @submit.prevent="save">
      <div class="field">
        <label>用户名</label>
        <input v-model.trim="draft" maxlength="48" autocomplete="username" placeholder="请输入用户名"
          :class="{ 'is-invalid': fieldErrors.draft }" @input="fieldErrors.draft = ''; failure = ''" />
        <p v-if="fieldErrors.draft" class="field-error">{{ fieldErrors.draft }}</p>
      </div>
      <div class="field">
        <label>当前密码</label>
        <input v-model="current" type="password" autocomplete="current-password" placeholder="请输入当前密码"
          :class="{ 'is-invalid': fieldErrors.current }" @input="fieldErrors.current = ''; failure = ''" />
        <p v-if="fieldErrors.current" class="field-error">{{ fieldErrors.current }}</p>
      </div>
      <div class="field">
        <label>新密码</label>
        <input v-model="password" type="password" autocomplete="new-password" placeholder="至少 8 个字符，留空保持原密码"
          :class="{ 'is-invalid': fieldErrors.password }" @input="fieldErrors.password = ''; failure = ''" />
        <p v-if="fieldErrors.password" class="field-error">{{ fieldErrors.password }}</p>
      </div>
      <div class="field">
        <label>确认新密码</label>
        <input v-model="confirm" type="password" autocomplete="new-password" placeholder="请再次输入新密码"
          :class="{ 'is-invalid': fieldErrors.confirm }" @input="fieldErrors.confirm = ''; failure = ''" />
        <p v-if="fieldErrors.confirm" class="field-error">{{ fieldErrors.confirm }}</p>
      </div>
      <p v-if="failure" role="alert" class="text-xs text-destructive">{{ failure }}</p>
      <div class="flex justify-end gap-2">
        <Button type="button" variant="outline" :disabled="busy" @click="opened = false">取消</Button>
        <Button type="submit" :disabled="busy">保存修改</Button>
      </div>
    </form>
  </Dialog>
</template>

<style scoped>
.field { display: grid; gap: 6px; }
input { width: 100%; padding: 9px 12px; border: 1px solid var(--input); border-radius: 8px; background: var(--background); }
input:focus { outline: none; box-shadow: 0 0 0 2px var(--ring); }
input.is-invalid { border-color: var(--destructive); box-shadow: 0 0 0 2px color-mix(in oklab, var(--destructive) 25%, transparent); }
.field-error { font-size: 0.75rem; color: var(--destructive); }
</style>
