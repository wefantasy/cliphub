<script setup lang="ts">
import { nextTick, onBeforeUnmount, onDeactivated, ref } from 'vue'

/**
 * Click-to-open floating panel anchored to its trigger. The panel is teleported to <body>
 * with fixed positioning so it is not clipped by scrolling modal bodies, and sits above
 * modals (z-60 > Modal's z-50). Esc / outside click / item click (via `close`) dismiss it.
 */
const props = withDefaults(defineProps<{ align?: 'start' | 'end'; width?: string }>(), { align: 'start', width: '16rem' })
const open = ref(false)
const trigger = ref<HTMLElement | null>(null)
const panel = ref<HTMLElement | null>(null)
const pos = ref<Record<string, string>>({})

function place() {
  const r = trigger.value?.getBoundingClientRect()
  if (!r) return
  const vh = window.innerHeight
  const below = vh - r.bottom - 8
  const above = r.top - 8
  const style: Record<string, string> = { width: props.width }
  if (below >= 220 || below >= above) {
    style.top = `${r.bottom + 4}px`
    style.maxHeight = `${Math.max(120, below)}px`
  } else {
    style.bottom = `${vh - r.top + 4}px`
    style.maxHeight = `${Math.max(120, above)}px`
  }
  if (props.align === 'end') style.right = `${Math.max(8, window.innerWidth - r.right)}px`
  else style.left = `${Math.max(8, r.left)}px`
  pos.value = style
}

function onDocMousedown(e: MouseEvent) {
  const t = e.target as Node
  if (panel.value?.contains(t) || trigger.value?.contains(t)) return
  close()
}

async function show() {
  place()
  open.value = true
  document.addEventListener('mousedown', onDocMousedown, true)
  window.addEventListener('resize', close)
  await nextTick()
  panel.value?.querySelector<HTMLElement>('button, input')?.focus()
}

function close() {
  if (!open.value) return
  open.value = false
  document.removeEventListener('mousedown', onDocMousedown, true)
  window.removeEventListener('resize', close)
}

// Teleported content is not hidden by KeepAlive; close when the view is deactivated.
onDeactivated(close)

function toggle() {
  if (open.value) close()
  else show()
}

function onPanelKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    close()
    trigger.value?.querySelector<HTMLElement>('button')?.focus()
    return
  }
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    const items = Array.from(panel.value?.querySelectorAll<HTMLElement>('[data-menu-item]') ?? [])
    if (!items.length) return
    e.preventDefault()
    e.stopPropagation()
    const idx = items.indexOf(document.activeElement as HTMLElement)
    const next = e.key === 'ArrowDown' ? (idx + 1) % items.length : (idx - 1 + items.length) % items.length
    items[next]?.focus()
  }
}

onBeforeUnmount(close)
defineExpose({ close })
</script>

<template>
  <span ref="trigger" class="inline-flex">
    <slot name="trigger" :toggle="toggle" :open="open" />
  </span>
  <Teleport to="body">
    <div
      v-if="open"
      ref="panel"
      class="fixed z-[60] overflow-auto rounded-lg border border-line bg-elevated p-1 shadow-[var(--shadow-pop)]"
      :style="pos"
      @keydown="onPanelKeydown"
    >
      <slot :close="close" />
    </div>
  </Teleport>
</template>
