<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpDown, Layers, ListEnd, Trash2 } from 'lucide-vue-next'
import type { ClipboardItem } from '@/api'
import { useHistoryStore } from '@/stores/history'
import { useUiStore } from '@/stores/ui'
import EmptyState from '@/components/ui/EmptyState.vue'
import { itemIcon, itemText } from './clipMeta'

/** Toolbar button with a count badge that opens the paste-queue popover. */
const { t } = useI18n()
const history = useHistoryStore()
const ui = useUiStore()

const LONG_PRESS_MS = 220
const CANCEL_MOVE_PX = 8
const AUTOSCROLL_EDGE_PX = 28
const AUTOSCROLL_STEP_PX = 4

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const listEl = ref<HTMLOListElement | null>(null)
const busy = ref(false)
const holdingIndex = ref<number | null>(null)
const settledIndex = ref<number | null>(null)

interface DragState {
  fromIndex: number
  overIndex: number
  item: ClipboardItem
  pointerY: number
  left: number
  width: number
  height: number
  grabOffsetY: number
  listTop: number
  listBottom: number
  initialScrollTop: number
  rowOffsetTops: number[]
  rowHeights: number[]
  rowMidpoints: number[]
}

const drag = ref<DragState | null>(null)

let pending: {
  index: number
  item: ClipboardItem
  startX: number
  startY: number
  timer: ReturnType<typeof setTimeout>
} | null = null
let autoScrollRaf = 0
let settledTimer: ReturnType<typeof setTimeout> | undefined

watch(open, (v) => {
  if (v) {
    history.loadStack()
    document.addEventListener('mousedown', onOutside, true)
    document.addEventListener('keydown', onPopoverKeydown, true)
  } else {
    cancelDrag()
    removePopoverListeners()
  }
})
onBeforeUnmount(() => {
  cancelDrag()
  clearTimeout(settledTimer)
  removePopoverListeners()
})

function removePopoverListeners() {
  document.removeEventListener('mousedown', onOutside, true)
  document.removeEventListener('keydown', onPopoverKeydown, true)
}

function onOutside(e: MouseEvent) {
  if (drag.value || pending) return
  if (root.value && !root.value.contains(e.target as Node)) open.value = false
}

function onPopoverKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && ui.modalDepth === 0 && !drag.value) {
    e.preventDefault()
    e.stopPropagation()
    open.value = false
  }
}

function itemLabel(item: ClipboardItem): string {
  return item.contentType === 'image' ? t('common.contentType.image') : itemText(item)
}

function stopAutoScroll() {
  if (autoScrollRaf) {
    cancelAnimationFrame(autoScrollRaf)
    autoScrollRaf = 0
  }
}

function detachDragListeners() {
  window.removeEventListener('pointermove', onPointerMove)
  window.removeEventListener('pointerup', onPointerUp)
  window.removeEventListener('pointercancel', cancelDrag)
  window.removeEventListener('blur', cancelDrag)
  window.removeEventListener('keydown', onDragKeydown, { capture: true })
}

function cancelDrag() {
  if (pending) {
    clearTimeout(pending.timer)
    pending = null
  }
  holdingIndex.value = null
  drag.value = null
  stopAutoScroll()
  document.documentElement.classList.remove('command-dragging')
  detachDragListeners()
}

function onDragKeydown(e: KeyboardEvent) {
  if (e.key !== 'Escape') return
  e.preventDefault()
  e.stopPropagation()
  cancelDrag()
}

function computeOverIndex(state: DragState): number {
  const ol = listEl.value
  const scrollDelta = ol ? ol.scrollTop - state.initialScrollTop : 0
  const adjustedCenterY = state.pointerY - state.grabOffsetY + state.height / 2 + scrollDelta
  const mids = state.rowMidpoints
  let target = state.fromIndex
  while (target + 1 < mids.length && adjustedCenterY > mids[target + 1]) {
    target++
  }
  while (target - 1 >= 0 && adjustedCenterY < mids[target - 1]) {
    target--
  }
  return target
}

function tickAutoScroll() {
  const state = drag.value
  const ol = listEl.value
  if (!state || !ol) {
    autoScrollRaf = 0
    return
  }
  const topDist = state.pointerY - state.listTop
  const bottomDist = state.listBottom - state.pointerY
  let delta = 0
  if (topDist < AUTOSCROLL_EDGE_PX) {
    delta = -Math.ceil(((AUTOSCROLL_EDGE_PX - Math.max(0, topDist)) / AUTOSCROLL_EDGE_PX) * AUTOSCROLL_STEP_PX)
  } else if (bottomDist < AUTOSCROLL_EDGE_PX) {
    delta = Math.ceil(((AUTOSCROLL_EDGE_PX - Math.max(0, bottomDist)) / AUTOSCROLL_EDGE_PX) * AUTOSCROLL_STEP_PX)
  }
  if (delta !== 0) {
    const prevTop = ol.scrollTop
    ol.scrollTop += delta
    if (ol.scrollTop !== prevTop) {
      state.overIndex = computeOverIndex(state)
    }
  }
  autoScrollRaf = requestAnimationFrame(tickAutoScroll)
}

function startDrag(index: number, item: ClipboardItem, pointerY: number) {
  const ol = listEl.value
  if (!ol) {
    cancelDrag()
    return
  }
  const rowEls = Array.from(ol.querySelectorAll<HTMLElement>('[data-queue-index]'))
  if (index < 0 || index >= rowEls.length) {
    cancelDrag()
    return
  }
  const listRect = ol.getBoundingClientRect()
  const rowRects = rowEls.map((el) => el.getBoundingClientRect())
  const rowOffsetTops = rowEls.map((el) => el.offsetTop)
  const rowHeights = rowRects.map((r) => r.height)
  const rowMidpoints = rowRects.map((r) => r.top + r.height / 2)
  const draggedRect = rowRects[index]

  clearTimeout(settledTimer)
  settledIndex.value = null
  holdingIndex.value = null
  pending = null

  drag.value = {
    fromIndex: index,
    overIndex: index,
    item,
    pointerY,
    left: draggedRect.left,
    width: draggedRect.width,
    height: draggedRect.height,
    grabOffsetY: pointerY - draggedRect.top,
    listTop: listRect.top,
    listBottom: listRect.bottom,
    initialScrollTop: ol.scrollTop,
    rowOffsetTops,
    rowHeights,
    rowMidpoints,
  }
  document.documentElement.classList.add('command-dragging')
  stopAutoScroll()
  autoScrollRaf = requestAnimationFrame(tickAutoScroll)
}

function onPointerDown(e: PointerEvent, index: number, item: ClipboardItem) {
  if (e.button !== 0 || busy.value || history.stack.length < 2) return
  if ((e.target as HTMLElement | null)?.closest('button')) return

  cancelDrag()
  holdingIndex.value = index
  const startX = e.clientX
  const startY = e.clientY
  const timer = setTimeout(() => {
    if (!pending) return
    startDrag(pending.index, pending.item, pending.startY)
  }, LONG_PRESS_MS)

  pending = { index, item, startX, startY, timer }
  window.addEventListener('pointermove', onPointerMove)
  window.addEventListener('pointerup', onPointerUp)
  window.addEventListener('pointercancel', cancelDrag)
  window.addEventListener('blur', cancelDrag)
  window.addEventListener('keydown', onDragKeydown, { capture: true })
}

function onPointerMove(e: PointerEvent) {
  if ((e.buttons & 1) === 0) {
    cancelDrag()
    return
  }
  if (!drag.value) {
    if (!pending) return
    pending.startY = e.clientY
    if (Math.hypot(e.clientX - pending.startX, e.clientY - pending.startY) > CANCEL_MOVE_PX) {
      cancelDrag()
    }
    return
  }
  e.preventDefault()
  drag.value.pointerY = e.clientY
  drag.value.overIndex = computeOverIndex(drag.value)
}

async function onPointerUp() {
  const active = drag.value
  if (!active) {
    cancelDrag()
    return
  }
  const { fromIndex, overIndex } = active
  cancelDrag()
  if (fromIndex !== overIndex) {
    const ok = await history.moveStackItem(fromIndex, overIndex)
    if (ok) {
      clearTimeout(settledTimer)
      settledIndex.value = overIndex
      settledTimer = setTimeout(() => {
        if (settledIndex.value === overIndex) settledIndex.value = null
      }, 550)
    }
  }
}

function rowTransform(index: number): string | undefined {
  const d = drag.value
  if (!d || index === d.fromIndex) return undefined
  if (d.fromIndex < index && index <= d.overIndex) return `translate3d(0, ${-d.height}px, 0)`
  if (d.overIndex <= index && index < d.fromIndex) return `translate3d(0, ${d.height}px, 0)`
  return 'translate3d(0, 0, 0)'
}

function displayIndex(index: number): number {
  const d = drag.value
  if (!d) return index + 1
  if (index === d.fromIndex) return d.overIndex + 1
  if (d.fromIndex < index && index <= d.overIndex) return index
  if (d.overIndex <= index && index < d.fromIndex) return index + 2
  return index + 1
}

function landingSlotTop(d: DragState): number {
  const base = d.rowOffsetTops[d.overIndex] ?? 0
  if (d.overIndex > d.fromIndex) {
    return base + (d.rowHeights[d.overIndex] ?? d.height) - d.height
  }
  return base
}

function floatingTop(d: DragState): number {
  return Math.min(Math.max(d.pointerY - d.grabOffsetY, d.listTop - 6), d.listBottom - d.height + 6)
}

async function popNext() {
  busy.value = true
  try {
    const popped = await history.popAndPaste()
    if (!popped) ui.info(t('history.stack.nothingToPop'))
  } finally {
    busy.value = false
  }
}

async function reverseQueue() {
  if (busy.value || history.stack.length < 2) return
  cancelDrag()
  const ol = listEl.value
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  const oldTops =
    ol && !reducedMotion
      ? Array.from(ol.querySelectorAll<HTMLElement>('[data-queue-index]')).map((el) => el.getBoundingClientRect().top)
      : []

  const request = history.reverseStack()
  if (ol && oldTops.length > 1) {
    await nextTick()
    const newRows = Array.from(ol.querySelectorAll<HTMLElement>('[data-queue-index]'))
    if (newRows.length === oldTops.length) {
      const n = newRows.length
      newRows.forEach((el, j) => {
        const dy = oldTops[n - 1 - j] - el.getBoundingClientRect().top
        el.style.transition = 'none'
        el.style.transform = `translate3d(0, ${dy}px, 0)`
      })
      void ol.offsetHeight
      requestAnimationFrame(() => {
        newRows.forEach((el) => {
          el.style.transition = 'transform 220ms cubic-bezier(0.22, 1, 0.36, 1)'
          el.style.transform = ''
        })
        setTimeout(() => {
          newRows.forEach((el) => {
            el.style.transition = ''
          })
        }, 240)
      })
    }
  }
  await request
}

async function removeItem(index: number) {
  if (busy.value) return
  cancelDrag()
  await history.removeStackItem(index)
}

async function clear() {
  cancelDrag()
  if (await history.clearStack()) ui.success(t('history.stack.cleared'))
}

defineExpose({ close: () => (open.value = false) })
</script>

<template>
  <div ref="root" class="relative">
    <button
      type="button"
      class="btn btn-ghost btn-icon relative"
      :class="open ? 'bg-active text-fg' : 'text-muted'"
      :title="t('history.stack.title')"
      @click="open = !open"
    >
      <Layers class="size-4" />
      <span
        v-if="history.stack.length"
        class="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-accent px-1 text-[0.625rem] leading-none font-semibold text-on-accent"
      >
        {{ history.stack.length }}
      </span>
    </button>

    <div
      v-if="open"
      class="absolute top-full right-0 z-40 mt-1.5 flex max-h-[min(26rem,calc(100vh-8rem))] w-[22rem] max-w-[calc(100vw-2rem)] flex-col overflow-hidden rounded-xl border border-line bg-elevated shadow-[var(--shadow-pop)]"
    >
      <header class="shrink-0 border-b border-line px-3 py-2.5">
        <h3 class="text-sm font-semibold">{{ t('history.stack.title') }}</h3>
        <p class="hint mt-0.5">{{ t('history.stack.description') }}</p>
      </header>
      <ol v-if="history.stack.length" ref="listEl" class="relative min-h-0 flex-1 overflow-auto p-1">
        <div
          v-if="drag"
          aria-hidden="true"
          class="queue-row-dragging pointer-events-none absolute inset-x-1 top-0 rounded-md border border-dashed border-line-strong bg-hover/40"
          :style="{ height: `${drag.height}px`, transform: `translate3d(0, ${landingSlotTop(drag)}px, 0)` }"
        />
        <li
          v-for="(item, i) in history.stack"
          :key="`${item.id}-${i}`"
          :data-queue-index="i"
          class="group flex cursor-default items-center gap-2 rounded-md px-2 py-1.5 select-none"
          :class="[
            drag ? 'queue-row-dragging' : 'transition-colors duration-150',
            drag && drag.fromIndex === i ? 'pointer-events-none opacity-0' : '',
            !drag && displayIndex(i) === 1 ? 'bg-accent-soft' : '',
            drag && drag.fromIndex !== i && displayIndex(i) === 1 ? 'bg-accent-soft' : '',
            !drag && i !== 0 ? 'hover:bg-hover' : '',
            holdingIndex === i ? 'scale-[0.985] bg-hover transition-transform duration-150' : '',
            settledIndex === i ? 'animate-drop-pop' : '',
          ]"
          :style="{ transform: rowTransform(i) }"
          @pointerdown="onPointerDown($event, i, item)"
        >
          <span class="w-4 shrink-0 text-right text-[0.6875rem] tabular-nums text-subtle">{{ displayIndex(i) }}</span>
          <component :is="itemIcon(item)" class="size-3.5 shrink-0 text-subtle" />
          <span class="min-w-0 flex-1 truncate text-[0.8125rem]">
            {{ itemLabel(item) }}
          </span>
          <button
            v-if="!drag"
            type="button"
            tabindex="-1"
            class="btn btn-ghost btn-icon btn-xs shrink-0 text-subtle opacity-0 transition-opacity hover:text-danger group-hover:opacity-100 focus-visible:opacity-100"
            :title="t('history.stack.removeItem')"
            :aria-label="t('history.stack.removeItem')"
            @pointerdown.stop
            @click.stop="removeItem(i)"
          >
            <Trash2 class="size-3.5" />
          </button>
        </li>
      </ol>
      <EmptyState v-else :icon="Layers" :title="t('history.stack.empty')" class="py-6" />
      <footer class="flex shrink-0 items-center gap-1.5 border-t border-line px-3 py-2">
        <button
          type="button"
          class="btn btn-sm btn-ghost"
          :disabled="history.stack.length < 2 || busy"
          :title="t('history.stack.reverseTooltip')"
          @click="reverseQueue"
        >
          <ArrowUpDown class="size-3.5" />
          {{ t('history.stack.reverse') }}
        </button>
        <button
          type="button"
          class="btn btn-sm btn-ghost"
          :disabled="!history.stack.length || busy"
          @click="clear"
        >
          <Trash2 class="size-3.5" />
          {{ t('history.stack.clear') }}
        </button>
        <button
          type="button"
          class="btn btn-sm btn-primary ml-auto"
          :disabled="!history.stack.length || busy"
          @click="popNext"
        >
          <ListEnd class="size-3.5" />
          {{ t('history.stack.popNext') }}
        </button>
      </footer>
    </div>

    <Teleport to="body">
      <div
        v-if="drag"
        class="pointer-events-none fixed top-0 left-0 z-[80]"
        :style="{ width: `${drag.width}px`, transform: `translate3d(${drag.left}px, ${floatingTop(drag)}px, 0)` }"
      >
        <div class="animate-drag-pickup">
          <div class="flex items-center gap-2 rounded-md border border-accent/50 bg-elevated px-2 py-1.5 shadow-[var(--shadow-pop)]">
            <span class="w-4 shrink-0 text-right text-[0.6875rem] font-medium tabular-nums text-accent">{{ drag.overIndex + 1 }}</span>
            <component :is="itemIcon(drag.item)" class="size-3.5 shrink-0 text-accent" />
            <span class="min-w-0 flex-1 truncate text-[0.8125rem] font-medium text-fg">
              {{ itemLabel(drag.item) }}
            </span>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>
