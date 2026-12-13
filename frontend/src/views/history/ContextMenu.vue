<script setup lang="ts">
import { nextTick, onBeforeUnmount, onDeactivated, onMounted, ref, type Component } from 'vue'

export interface ContextMenuEntry {
  label: string
  icon?: Component
  /** Shortcut hint shown on the right (already formatted). */
  hint?: string
  danger?: boolean
  disabled?: boolean
  /** Draws a divider above this entry. */
  separated?: boolean
  action: () => void
}

/** Small floating menu at viewport coordinates; closes on outside click, Esc, scroll, resize or blur. */
const props = defineProps<{ x: number; y: number; entries: ContextMenuEntry[] }>()
const emit = defineEmits<{ close: [] }>()

const menu = ref<HTMLElement | null>(null)
const pos = ref({ left: props.x, top: props.y })

const MARGIN = 6

onMounted(async () => {
  await nextTick()
  const el = menu.value
  if (!el) return
  const r = el.getBoundingClientRect()
  pos.value = {
    left: Math.max(MARGIN, Math.min(props.x, window.innerWidth - r.width - MARGIN)),
    top: Math.max(MARGIN, Math.min(props.y, window.innerHeight - r.height - MARGIN)),
  }
  document.addEventListener('mousedown', onOutside, true)
  document.addEventListener('keydown', onKeydown, true)
  window.addEventListener('blur', close)
  window.addEventListener('resize', close)
  document.addEventListener('scroll', close, true)
})
onBeforeUnmount(() => {
  document.removeEventListener('mousedown', onOutside, true)
  document.removeEventListener('keydown', onKeydown, true)
  window.removeEventListener('blur', close)
  window.removeEventListener('resize', close)
  document.removeEventListener('scroll', close, true)
})

function close() {
  emit('close')
}
// Teleported content is not hidden by KeepAlive; close when the view is deactivated.
onDeactivated(close)

function onOutside(e: MouseEvent) {
  if (menu.value && !menu.value.contains(e.target as Node)) close()
}
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    close()
  }
}
function run(entry: ContextMenuEntry) {
  if (entry.disabled) return
  close()
  entry.action()
}
</script>

<template>
  <Teleport to="body">
    <div
      ref="menu"
      role="menu"
      class="fixed z-50 min-w-48 rounded-lg border border-line bg-elevated p-1 text-[0.8125rem] shadow-[var(--shadow-pop)]"
      :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
      @contextmenu.prevent
    >
      <template v-for="(entry, i) in entries" :key="i">
        <div v-if="entry.separated && i > 0" class="my-1 h-px bg-line" />
        <button
          type="button"
          role="menuitem"
          tabindex="-1"
          class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left disabled:opacity-50"
          :class="entry.danger ? 'text-danger hover:bg-danger-soft' : 'text-fg hover:bg-hover'"
          :disabled="entry.disabled"
          @mousedown.prevent
          @click="run(entry)"
        >
          <component :is="entry.icon" v-if="entry.icon" class="size-3.5 shrink-0" />
          <span class="flex-1 truncate">{{ entry.label }}</span>
          <span v-if="entry.hint" class="pl-3 font-mono text-[0.6875rem] text-subtle">{{ entry.hint }}</span>
        </button>
      </template>
    </div>
  </Teleport>
</template>
