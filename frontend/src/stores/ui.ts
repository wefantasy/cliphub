import { defineStore } from 'pinia'
import { ref } from 'vue'

export type ToastKind = 'info' | 'success' | 'error' | 'warning'

export interface Toast {
  id: number
  kind: ToastKind
  title?: string
  message: string
  timeout: number
}

export interface ConfirmOptions {
  title: string
  message?: string
  confirmText?: string
  cancelText?: string
  /** Renders the confirm button as destructive. */
  danger?: boolean
}

interface PendingConfirm extends ConfirmOptions {
  resolve: (ok: boolean) => void
}

let seq = 0

/** Global toasts + confirm dialog. Rendered once in App.vue. */
export const useUiStore = defineStore('ui', () => {
  const toasts = ref<Toast[]>([])
  const pendingConfirm = ref<PendingConfirm | null>(null)
  /** Number of open modals; global shortcuts (Esc to hide window, etc.) are suppressed while > 0. */
  const modalDepth = ref(0)

  function toast(message: string, kind: ToastKind = 'info', opts: { title?: string; timeout?: number } = {}) {
    const id = ++seq
    const timeout = opts.timeout ?? (kind === 'error' ? 6000 : 2600)
    toasts.value.push({ id, kind, message, title: opts.title, timeout })
    if (toasts.value.length > 5) toasts.value.shift()
    if (timeout > 0) setTimeout(() => dismiss(id), timeout)
    return id
  }
  const success = (m: string, title?: string) => toast(m, 'success', { title })
  const error = (m: string, title?: string) => toast(m, 'error', { title })
  const info = (m: string, title?: string) => toast(m, 'info', { title })
  const warning = (m: string, title?: string) => toast(m, 'warning', { title })

  function dismiss(id: number) {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }

  /** Promise-based confirm dialog: `if (await ui.confirm({...})) ...` */
  function confirm(opts: ConfirmOptions): Promise<boolean> {
    pendingConfirm.value?.resolve(false)
    return new Promise((resolve) => {
      pendingConfirm.value = { ...opts, resolve }
    })
  }
  function resolveConfirm(ok: boolean) {
    const p = pendingConfirm.value
    pendingConfirm.value = null
    p?.resolve(ok)
  }

  return { toasts, toast, success, error, info, warning, dismiss, pendingConfirm, confirm, resolveConfirm, modalDepth }
})
