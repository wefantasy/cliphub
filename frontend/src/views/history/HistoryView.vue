<script setup lang="ts">
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ClipboardList, ClipboardPaste, Copy, Layers, MousePointerClick, Pin, SearchX, Star, Trash2, Type } from 'lucide-vue-next'
import { onBackendEvent, type ClipboardItem } from '@/api'
import { useAppStore } from '@/stores/app'
import { useHistoryStore } from '@/stores/history'
import { useUiStore } from '@/stores/ui'
import EmptyState from '@/components/ui/EmptyState.vue'
import Spinner from '@/components/ui/Spinner.vue'
import { hotkeyTokens, isEditableTarget, isMac, isModPressed } from '@/utils/hotkey'
import ClipDetail from './ClipDetail.vue'
import ClipRow from './ClipRow.vue'
import ContextMenu, { type ContextMenuEntry } from './ContextMenu.vue'
import HistoryToolbar from './HistoryToolbar.vue'
import SelectionBar from './SelectionBar.vue'
import ShortcutHints from './ShortcutHints.vue'
import { useClipActions } from './useClipActions'

/** Distance from the bottom of the list (px) at which the next page is requested. */
const LOAD_MORE_THRESHOLD = 240

const { t } = useI18n()
const history = useHistoryStore()
const app = useAppStore()
const ui = useUiStore()
const actions = useClipActions()

const toolbar = ref<InstanceType<typeof HistoryToolbar> | null>(null)
const listEl = ref<HTMLElement | null>(null)

// ----- backend events (stay subscribed while the view is cached by KeepAlive) -----
onBackendEvent('clipboard:captured', (item) => history.onCaptured(item))
onBackendEvent('clipboard:current_changed', (hash) => history.onCurrentChanged(hash))
onBackendEvent('clipboard:deleted', (id) => history.onDeleted(id))
onBackendEvent('clipboard:cleared', () => history.onCleared())
onBackendEvent('clipboard:stack_changed', (items) => history.onStackChanged(items ?? []))

// ----- filters → reload -----
watch(
  () => [history.query, history.scope, history.contentFilter, history.sourceApp],
  () => {
    history.clearSelection()
    history.refresh()
    listEl.value?.scrollTo({ top: 0 })
  },
)

// ----- list scrolling / paging -----
function maybeLoadMore() {
  const el = listEl.value
  if (!el || !history.hasMore) return
  if (el.scrollTop + el.clientHeight >= el.scrollHeight - LOAD_MORE_THRESHOLD) history.loadMore()
}
// Keep requesting pages while the loaded rows don't fill the viewport.
watch(
  () => history.items.length,
  () => nextTick(maybeLoadMore),
)

watch(
  [() => history.activeId, () => history.activeMovedSeq],
  async ([id]) => {
    if (!id) return
    await nextTick()
    const row = listEl.value?.querySelector<HTMLElement>(`[data-id="${CSS.escape(id)}"]`)
    row?.scrollIntoView({ block: 'nearest' })
    maybeLoadMore()
  },
)

/** Rows that fit in the list viewport (for PageUp / PageDown). */
function pageSize(): number {
  const el = listEl.value
  const row = el?.querySelector<HTMLElement>('[data-id]')
  if (!el || !row || !row.offsetHeight) return 8
  return Math.max(1, Math.floor(el.clientHeight / row.offsetHeight) - 1)
}

// ----- row interactions -----
function onRowSelect(item: ClipboardItem, e: MouseEvent) {
  if (e.shiftKey) history.selectRange(item.id)
  else if (isModPressed(e)) history.toggleSelected(item.id)
  else history.selectSingle(item.id)
}

const contextMenu = ref<{ x: number; y: number; item: ClipboardItem } | null>(null)

function onRowContextMenu(item: ClipboardItem, e: MouseEvent) {
  if (!history.selectedIds.has(item.id)) history.selectSingle(item.id)
  else history.activeId = item.id
  toolbar.value?.closePopovers()
  contextMenu.value = { x: e.clientX, y: e.clientY, item }
}

const modHint = (key: string) => hotkeyTokens(`${isMac() ? 'Cmd' : 'Ctrl'}+${key}`).join(isMac() ? '' : '+')

const contextEntries = computed<ContextMenuEntry[]>(() => {
  const item = contextMenu.value?.item
  if (!item) return []
  return [
    { label: t('history.actions.paste'), icon: ClipboardPaste, hint: hotkeyTokens('Enter').join(''), action: () => actions.paste(item) },
    { label: t('history.actions.pastePlain'), icon: Type, action: () => actions.paste(item, true) },
    { label: t('history.actions.copy'), icon: Copy, hint: modHint('C'), action: () => actions.copy(item) },
    {
      label: item.pinned ? t('history.actions.unpin') : t('history.actions.pin'),
      icon: Pin,
      hint: modHint('P'),
      separated: true,
      action: () => actions.togglePinned(item),
    },
    {
      label: item.favorite ? t('history.actions.unfavorite') : t('history.actions.favorite'),
      icon: Star,
      hint: modHint('D'),
      action: () => actions.toggleFavorite(item),
    },
    { label: t('history.actions.addToStack'), icon: Layers, action: () => actions.addToStack([item.id]) },
    {
      label: t('history.actions.delete'),
      icon: Trash2,
      hint: modHint('Backspace'),
      danger: true,
      separated: true,
      action: () => actions.remove(item),
    },
  ]
})

// ----- keyboard -----
function onKeydown(e: KeyboardEvent) {
  if (e.defaultPrevented || ui.modalDepth > 0 || e.isComposing || e.keyCode === 229) return
  const searchEl = toolbar.value?.searchInput ?? null
  const inSearch = !!searchEl && e.target === searchEl
  const editable = isEditableTarget(e.target)
  const navigable = !editable || inSearch
  const mod = isModPressed(e)
  const active = history.activeItem

  const consume = (fn: () => void) => {
    e.preventDefault()
    fn()
  }

  if (!mod && !e.altKey) {
    switch (e.key) {
      case 'ArrowDown':
      case 'ArrowUp':
        if (!navigable || e.shiftKey) return
        contextMenu.value = null
        return consume(() => history.moveActive(e.key === 'ArrowDown' ? 1 : -1))
      case 'PageDown':
      case 'PageUp':
        if (!navigable) return
        return consume(() => history.moveActive((e.key === 'PageDown' ? 1 : -1) * pageSize()))
      case 'Home':
      case 'End':
        if (editable) return
        return consume(() => history.moveActive(e.key === 'End' ? Infinity : -Infinity))
      case 'Enter': {
        const tag = (e.target as HTMLElement | null)?.tagName
        if (!navigable || tag === 'BUTTON' || tag === 'A' || !active) return
        return consume(() => actions.paste(active, e.shiftKey))
      }
      case 'Escape':
        if (contextMenu.value) return consume(() => (contextMenu.value = null))
        if (history.selectedIds.size) return consume(() => history.clearSelection())
        if (toolbar.value?.searchText || history.query) return consume(() => toolbar.value?.clearSearch())
        // Otherwise let it bubble: App.vue hides the window.
        return
    }
    // Typing anywhere outside a field starts a search.
    if (!editable && e.key.length === 1 && !e.ctrlKey && !e.metaKey && e.key !== ' ') toolbar.value?.focusSearch()
    return
  }

  if (!mod || e.altKey) return
  switch (e.code) {
    case 'KeyC': {
      if (e.shiftKey || !active) return
      if (window.getSelection()?.toString()) return
      if (editable) {
        const input = e.target as HTMLInputElement
        if (!inSearch || input.selectionStart !== input.selectionEnd) return
      }
      return consume(() => actions.copy(active))
    }
    case 'KeyP':
      if (e.shiftKey || !active) return
      return consume(() => actions.togglePinned(active))
    case 'KeyD':
      if (e.shiftKey || !active) return
      return consume(() => actions.toggleFavorite(active))
    case 'KeyF':
      if (e.shiftKey) return
      return consume(() => toolbar.value?.focusSearch(true))
    case 'Backspace':
    case 'Delete':
      // Cmd+Backspace edits text in a non-empty search field (delete to line start on macOS).
      if (!active || (editable && !inSearch) || (inSearch && searchEl?.value)) return
      return consume(() => actions.remove(active))
  }
}

// ----- activation / window focus -----
function focusSearchIfIdle() {
  const el = document.activeElement
  if (!el || el === document.body) toolbar.value?.focusSearch()
}

function onWindowFocus() {
  if (ui.modalDepth > 0) return
  history.refresh({ keepLoaded: true })
  history.loadCurrentHash()
  history.loadStack()
  focusSearchIfIdle()
}

let listening = false
function startListening() {
  if (listening) return
  listening = true
  document.addEventListener('keydown', onKeydown)
  window.addEventListener('focus', onWindowFocus)
}
function stopListening() {
  if (!listening) return
  listening = false
  document.removeEventListener('keydown', onKeydown)
  window.removeEventListener('focus', onWindowFocus)
}

onActivated(() => {
  startListening()
  history.refresh(history.loaded ? { keepLoaded: true } : {})
  history.loadCurrentHash()
  history.loadSourceApps()
  history.loadStack()
  nextTick(() => toolbar.value?.focusSearch())
})
onDeactivated(() => {
  stopListening()
  contextMenu.value = null
  toolbar.value?.closePopovers()
})
onBeforeUnmount(stopListening)

// ----- empty states -----
const emptyState = computed(() => {
  if (history.hasFilter) {
    return { icon: SearchX, title: t('history.empty.noResultsTitle'), description: t('history.empty.noResultsDescription') }
  }
  return {
    icon: ClipboardList,
    title: t('history.empty.noItemsTitle'),
    description: app.incognito ? t('history.empty.incognito') : t('history.empty.noItemsDescription'),
  }
})
</script>

<template>
  <div class="flex flex-col overflow-hidden bg-app">
    <HistoryToolbar ref="toolbar" />
    <SelectionBar v-if="history.selectedIds.size" />

    <div class="flex min-h-0 flex-1">
      <!-- List -->
      <section class="flex w-[46%] max-w-[36rem] min-w-[17rem] shrink-0 flex-col border-r border-line">
        <div ref="listEl" class="min-h-0 flex-1 overflow-y-auto p-1.5" @scroll.passive="maybeLoadMore">
          <div v-if="!history.loaded && history.loading" class="flex justify-center py-10"><Spinner /></div>
          <EmptyState
            v-else-if="!history.items.length"
            :icon="emptyState.icon"
            :title="emptyState.title"
            :description="emptyState.description"
          >
            <button v-if="history.hasFilter" class="btn btn-sm" @click="history.resetFilters()">
              {{ t('history.filter.clear') }}
            </button>
          </EmptyState>
          <template v-else>
            <ClipRow
              v-for="item in history.items"
              :key="item.id"
              :item="item"
              :active="item.id === history.activeId"
              :selected="history.selectedIds.has(item.id)"
              @select="onRowSelect(item, $event)"
              @open="actions.paste(item)"
              @contextmenu="onRowContextMenu(item, $event)"
              @pin="actions.togglePinned(item)"
              @favorite="actions.toggleFavorite(item)"
              @copy="actions.copy(item)"
              @delete="actions.remove(item)"
            />
            <div v-if="history.loadingMore" class="flex justify-center py-3"><Spinner /></div>
          </template>
        </div>
      </section>

      <!-- Detail -->
      <section class="flex min-w-0 flex-1 flex-col bg-surface">
        <ClipDetail v-if="history.activeItem" :item="history.activeItem" />
        <div v-else-if="history.items.length" class="flex flex-1 items-center justify-center">
          <EmptyState :icon="MousePointerClick" :title="t('history.empty.noSelection')" />
        </div>
      </section>
    </div>

    <ShortcutHints />

    <ContextMenu
      v-if="contextMenu"
      :key="`${contextMenu.x},${contextMenu.y}`"
      :x="contextMenu.x"
      :y="contextMenu.y"
      :entries="contextEntries"
      @close="contextMenu = null"
    />
  </div>
</template>
