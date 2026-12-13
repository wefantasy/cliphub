<script lang="ts">
/** Open modals in opening order; only the topmost one reacts to document-level keys. */
const openStack: symbol[] = []
</script>

<script setup lang="ts">
import { onBeforeUnmount, watch, nextTick, ref } from 'vue'
import { X } from 'lucide-vue-next'
import { useUiStore } from '@/stores/ui'

/**
 * Generic modal dialog.
 * <Modal v-model:open="show" :title="t('x')" size="lg"> body <template #footer>…</template></Modal>
 */
const props = withDefaults(
  defineProps<{
    title?: string
    size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
    /** Allow closing via Esc / backdrop / X. */
    closable?: boolean
    /** Remove default body padding. */
    flush?: boolean
    /** Render above regular modals (used by the global confirm dialog). */
    elevated?: boolean
  }>(),
  { size: 'md', closable: true, flush: false, elevated: false },
)
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{
  close: []
  /** Keydown that happened while this modal is topmost but focus is outside its panel (e.g. on <body>). */
  keydown: [e: KeyboardEvent]
}>()
const ui = useUiStore()
const panel = ref<HTMLElement | null>(null)

const widths: Record<string, string> = {
  sm: 'max-w-sm',
  md: 'max-w-lg',
  lg: 'max-w-2xl',
  xl: 'max-w-4xl',
  full: 'max-w-[calc(100vw-3rem)] h-[calc(100vh-3rem)]',
}

const token = Symbol('modal')
let counted = false

function activate() {
  ui.modalDepth++
  counted = true
  openStack.push(token)
  document.addEventListener('keydown', onDocKeydown)
}
function deactivate() {
  ui.modalDepth--
  counted = false
  const i = openStack.indexOf(token)
  if (i >= 0) openStack.splice(i, 1)
  document.removeEventListener('keydown', onDocKeydown)
}

watch(
  open,
  async (v) => {
    if (v && !counted) {
      activate()
      await nextTick()
      const focusable =
        panel.value?.querySelector<HTMLElement>('[autofocus]') ??
        panel.value?.querySelector<HTMLElement>('input, textarea, select, button:not([data-modal-close])')
      focusable?.focus()
    } else if (!v && counted) {
      deactivate()
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => {
  if (counted) deactivate()
})

function close() {
  if (!props.closable) return
  open.value = false
  emit('close')
}

// Listening on document (not the panel) keeps Esc working when WebKit leaves focus on <body>
// after a button click.
function onDocKeydown(e: KeyboardEvent) {
  if (openStack[openStack.length - 1] !== token) return
  if (e.defaultPrevented || e.isComposing || e.keyCode === 229) return
  if (e.key === 'Escape') {
    e.preventDefault()
    close()
    return
  }
  if (!panel.value?.contains(e.target as Node)) emit('keydown', e)
}
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-150 ease-out"
      enter-from-class="opacity-0"
      leave-active-class="transition duration-100 ease-in"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open"
        class="fixed inset-0 flex items-center justify-center bg-black/40 p-6 backdrop-blur-[2px]"
        :class="elevated ? 'z-[70]' : 'z-50'"
        @mousedown.self="close"
      >
        <div
          ref="panel"
          tabindex="-1"
          role="dialog"
          aria-modal="true"
          class="flex max-h-full w-full flex-col overflow-hidden rounded-xl outline-none border border-line bg-elevated shadow-[var(--shadow-pop)]"
          :class="widths[size]"
        >
          <header v-if="title || $slots.header || closable" class="flex shrink-0 items-center gap-2 border-b border-line px-4 py-2.5">
            <slot name="header">
              <h2 class="flex-1 truncate text-sm font-semibold">{{ title }}</h2>
            </slot>
            <button v-if="closable" data-modal-close class="btn btn-ghost btn-icon btn-sm ml-auto" @click="close">
              <X class="size-4" />
            </button>
          </header>
          <div class="min-h-0 flex-1 overflow-auto" :class="flush ? '' : 'p-4'">
            <slot />
          </div>
          <footer v-if="$slots.footer" class="flex shrink-0 items-center justify-end gap-2 border-t border-line px-4 py-2.5">
            <slot name="footer" />
          </footer>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>
