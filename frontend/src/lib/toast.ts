import { toast as sonner, type ExternalToast } from 'vue-sonner'

function timed(type: 'success' | 'info' | 'warning' | 'error', duration: number) {
  return (message: string, options?: ExternalToast) =>
    sonner[type](message, { duration, ...options })
}

export const toast = {
  success: timed('success', 2000),
  info: timed('info', 3000),
  warning: timed('warning', 4000),
  error: timed('error', 5000),
  loading: sonner.loading,
  dismiss: sonner.dismiss,
}
