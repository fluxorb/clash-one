import { onUnmounted, ref, shallowRef, watch, type Ref } from 'vue'

export function useTrafficPage<T extends { page: number }>(
  period: Ref<string>, filter: Ref<string>, request: (page: number) => Promise<T>, search?: Ref<string>,
) {
  const data = shallowRef<T>()
  const failed = ref(false)
  const loading = ref(false)
  let version = 0
  let debounce: number | undefined

  async function load(page = 1) {
    const id = ++version
    loading.value = true
    failed.value = false
    try {
      const result = await request(page)
      if (version === id) data.value = result
    } catch {
      if (version === id) failed.value = true
    } finally {
      if (version === id) loading.value = false
    }
  }

  watch([period, filter, () => search?.value], (_, previous) => {
    version++
    window.clearTimeout(debounce)
    loading.value = true
    if (!search) data.value = undefined
    if (search && previous?.[2] !== undefined && previous[2] !== search.value) {
      debounce = window.setTimeout(() => load(), 200)
    } else load()
  }, { immediate: true })
  const timer = window.setInterval(() => {
    if (!document.hidden && !loading.value && (search || period.value !== 'yesterday')) load(data.value?.page)
  }, 15000)
  onUnmounted(() => {
    version++
    window.clearInterval(timer)
    window.clearTimeout(debounce)
  })
  return { data, failed, loading, load }
}
