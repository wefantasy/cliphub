<script setup lang="ts">
import { nextTick, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Pin, Play } from 'lucide-vue-next'
import type { Command } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useUiStore } from '@/stores/ui'
import HotkeyDisplay from '@/components/ui/HotkeyDisplay.vue'
import Spinner from '@/components/ui/Spinner.vue'
import CommandIcon from './CommandIcon.vue'
import { commandPreview, firstHotkey } from './commandMeta'

const subtitle = (cmd: Command) => cmd.description?.trim() || commandPreview(cmd)

const emit = defineEmits<{ run: [cmd: Command] }>()
const { t } = useI18n()
const store = useCommandsStore()
const ui = useUiStore()
const listEl = ref<HTMLElement | null>(null)

const DRAG_THRESHOLD = 6
const drag = ref<{ cmd: Command; x: number; y: number } | null>(null)
let pending: { cmd: Command; startX: number; startY: number } | null = null

function hasVisibleDropZones() {
  for (const el of document.querySelectorAll<HTMLElement>('[data-drop-folder]')) {
    if (el.getClientRects().length > 0) return true
  }
  return false
}

function effectiveFolderId(cmd: Command): string {
  return cmd.folderId && store.folderById.has(cmd.folderId) ? cmd.folderId : ''
}

function hitDropTarget(x: number, y: number): { folderId: string; label: string } | null {
  const el = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop-folder]')
  if (!el || el.dataset.dropFolder === undefined) return null
  return { folderId: el.dataset.dropFolder, label: el.dataset.dropLabel ?? '' }
}

function suppressNextClick() {
  const block = (ev: MouseEvent) => {
    ev.preventDefault()
    ev.stopPropagation()
  }
  window.addEventListener('click', block, { capture: true, once: true })
  setTimeout(() => window.removeEventListener('click', block, { capture: true }), 0)
}

function detachListeners() {
  window.removeEventListener('pointermove', onPointerMove)
  window.removeEventListener('pointerup', onPointerUp)
  window.removeEventListener('pointercancel', cancelDrag)
  window.removeEventListener('blur', cancelDrag)
  window.removeEventListener('keydown', onKeydown, { capture: true })
}

function cancelDrag() {
  pending = null
  drag.value = null
  store.draggingId = null
  store.dropTarget = null
  document.documentElement.classList.remove('command-dragging')
  detachListeners()
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Escape' || !drag.value) return
  e.preventDefault()
  e.stopPropagation()
  cancelDrag()
}

function onPointerMove(e: PointerEvent) {
  if ((e.buttons & 1) === 0) {
    cancelDrag()
    return
  }
  if (!drag.value) {
    if (!pending || Math.hypot(e.clientX - pending.startX, e.clientY - pending.startY) < DRAG_THRESHOLD) return
    drag.value = { cmd: pending.cmd, x: e.clientX, y: e.clientY }
    store.draggingId = pending.cmd.id
    document.documentElement.classList.add('command-dragging')
  } else {
    e.preventDefault()
    drag.value = { cmd: drag.value.cmd, x: e.clientX, y: e.clientY }
  }
  const hit = hitDropTarget(e.clientX, e.clientY)
  store.dropTarget = hit && hit.folderId !== effectiveFolderId(drag.value.cmd) ? hit.folderId : null
}

async function onPointerUp(e: PointerEvent) {
  const active = drag.value
  if (!active) {
    cancelDrag()
    return
  }
  const hit = hitDropTarget(e.clientX, e.clientY)
  const valid = hit && hit.folderId !== effectiveFolderId(active.cmd) ? hit : null
  cancelDrag()
  suppressNextClick()
  if (valid && (await store.moveCommand(active.cmd, valid.folderId))) {
    store.flashDrop(valid.folderId)
    ui.success(t('commands.folders.movedToFolder', { name: valid.label }))
  }
}

function onPointerDown(e: PointerEvent, cmd: Command) {
  if (e.button !== 0 || (e.target as HTMLElement | null)?.closest('button') || !hasVisibleDropZones()) return
  pending = { cmd, startX: e.clientX, startY: e.clientY }
  window.addEventListener('pointermove', onPointerMove)
  window.addEventListener('pointerup', onPointerUp)
  window.addEventListener('pointercancel', cancelDrag)
  window.addEventListener('blur', cancelDrag)
  window.addEventListener('keydown', onKeydown, { capture: true })
}

onDeactivated(cancelDrag)
onBeforeUnmount(cancelDrag)

function scrollToSelected() {
  nextTick(() => {
    listEl.value?.querySelector<HTMLElement>('[data-selected="true"]')?.scrollIntoView({ block: 'nearest' })
  })
}
watch(() => store.selectedId, scrollToSelected)

defineExpose({ scrollToSelected })
</script>

<template>
  <ul ref="listEl" role="listbox" class="min-h-0 flex-1 overflow-y-auto p-1.5">
    <li
      v-for="cmd in store.visible"
      :key="cmd.id"
      role="option"
      :aria-selected="cmd.id === store.selectedId"
      :data-selected="cmd.id === store.selectedId"
      class="group flex cursor-default items-center gap-2.5 rounded-lg px-2.5 py-2 transition-all duration-150 compact:gap-2 compact:py-1"
      :class="[
        cmd.id === store.selectedId ? 'bg-accent-soft' : store.draggingId ? '' : 'hover:bg-hover',
        store.draggingId === cmd.id
          ? 'scale-[0.98] opacity-40 ring-1 ring-inset ring-line-strong'
          : cmd.enabled
            ? ''
            : 'opacity-60',
      ]"
      @pointerdown="onPointerDown($event, cmd)"
      @click="store.selectedId = cmd.id"
      @dblclick="emit('run', cmd)"
    >
      <span
        class="flex size-7 shrink-0 items-center justify-center rounded-md text-[0.9375rem] compact:size-6 compact:text-sm"
        :class="cmd.id === store.selectedId ? 'bg-surface text-accent' : 'bg-hover text-muted'"
      >
        <CommandIcon :icon="cmd.icon" :kind="cmd.kind" />
      </span>
      <div class="min-w-0 flex-1">
        <div class="flex h-5 items-center gap-1.5">
          <div class="flex min-w-0 flex-1 items-center gap-1">
            <span
              class="min-w-0 truncate text-[0.8125rem] font-medium leading-5"
              :class="cmd.id === store.selectedId ? 'text-accent' : 'text-fg'"
            >
              {{ cmd.name }}
            </span>
            <Pin v-if="cmd.pinned" class="size-3 shrink-0 text-subtle" />
          </div>
          <HotkeyDisplay v-if="firstHotkey(cmd)" :hotkey="firstHotkey(cmd)" class="shrink-0" />
          <Spinner v-if="store.running.has(cmd.id)" class="shrink-0" />
          <button
            v-else-if="!store.draggingId"
            type="button"
            tabindex="-1"
            class="hidden size-5 shrink-0 items-center justify-center rounded text-accent transition-colors hover:bg-hover active:bg-active group-hover:inline-flex"
            :title="t('common.actions.run')"
            @click.stop="emit('run', cmd)"
            @dblclick.stop
          >
            <Play class="size-3.5" />
          </button>
        </div>
        <div
          v-if="!cmd.enabled || subtitle(cmd)"
          class="mt-0.5 flex items-center gap-1.5 text-[0.6875rem] leading-4 text-subtle compact:mt-0"
        >
          <span v-if="!cmd.enabled" class="badge badge-warning h-4 shrink-0 px-1 text-[0.625rem]">
            {{ t('common.state.disabled') }}
          </span>
          <span v-if="subtitle(cmd)" class="min-w-0 flex-1 truncate">{{ subtitle(cmd) }}</span>
        </div>
      </div>
    </li>
  </ul>
  <Teleport to="body">
    <div
      v-if="drag"
      class="pointer-events-none fixed left-0 top-0 z-[80]"
      :style="{ transform: `translate3d(${drag.x}px, ${drag.y}px, 0)` }"
    >
      <div class="-translate-x-1/2 -translate-y-1.5">
        <div class="animate-drag-pickup">
          <div
            class="relative flex size-10 items-center justify-center rounded-xl border bg-elevated text-lg text-accent shadow-[var(--shadow-pop)] transition-all duration-150"
            :class="store.dropTarget !== null ? 'scale-105 rotate-0 border-accent ring-2 ring-accent/20' : '-rotate-6 border-line-strong'"
          >
            <CommandIcon :icon="drag.cmd.icon" :kind="drag.cmd.kind" />
            <span
              v-if="store.dropTarget !== null"
              class="absolute -bottom-1 -right-1 flex size-4 items-center justify-center rounded-full bg-success text-[0.6875rem] font-bold leading-none text-white shadow-xs"
            >+</span>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>
