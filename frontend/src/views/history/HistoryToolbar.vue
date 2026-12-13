<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { Ellipsis, ListFilter, Pin, RefreshCw, Search, Star, Trash2, X } from 'lucide-vue-next'
import { CONTENT_KINDS, CONTENT_TYPES, type ContentKind } from '@/api'
import { useHistoryStore, type HistoryContentFilter, type HistoryScope } from '@/stores/history'
import Segmented from '@/components/ui/Segmented.vue'
import Select, { type SelectGroup, type SelectOption } from '@/components/ui/Select.vue'
import { modKey } from '@/utils/hotkey'
import { formatNumber } from '@/utils/format'
import ContextMenu, { type ContextMenuEntry } from './ContextMenu.vue'
import ClearHistoryDialog from './ClearHistoryDialog.vue'
import PasteStackPopover from './PasteStackPopover.vue'

const SEARCH_DEBOUNCE_MS = 150

const { t } = useI18n()
const history = useHistoryStore()

// ----- search (debounced into the store) -----
const searchInput = ref<HTMLInputElement | null>(null)
const searchText = ref(history.query)
let debounce: ReturnType<typeof setTimeout> | undefined
watch(searchText, (v) => {
  clearTimeout(debounce)
  debounce = setTimeout(() => (history.query = v), SEARCH_DEBOUNCE_MS)
})
watch(
  () => history.query,
  (q) => {
    if (q !== searchText.value) {
      clearTimeout(debounce)
      searchText.value = q
    }
  },
)
onBeforeUnmount(() => clearTimeout(debounce))

function clearSearch() {
  clearTimeout(debounce)
  searchText.value = ''
  history.query = ''
  searchInput.value?.focus()
}

// ----- filters -----
const scopeOptions = computed<{ value: HistoryScope; label: string; icon?: Component }[]>(() => [
  { value: 'all', label: t('history.scope.all') },
  { value: 'pinned', label: t('history.scope.pinned'), icon: Pin },
  { value: 'favorites', label: t('history.scope.favorites'), icon: Star },
])
const kindOptions = CONTENT_KINDS.filter((k): k is Exclude<ContentKind, 'plain'> => k !== 'plain')

const contentTopOptions = computed<SelectOption<HistoryContentFilter>[]>(() => [
  { value: '', label: t('history.filter.allContent') },
])

const contentGroups = computed<SelectGroup<HistoryContentFilter>[]>(() => [
  {
    label: t('history.filter.types'),
    options: CONTENT_TYPES.map((ct) => ({
      value: `type:${ct}` as HistoryContentFilter,
      label: t('common.contentType.' + ct),
    })),
  },
  {
    label: t('history.filter.kinds'),
    options: kindOptions.map((ck) => ({
      value: `kind:${ck}` as HistoryContentFilter,
      label: t('common.contentKind.' + ck),
    })),
  },
])

const sourceAppOptions = computed(() =>
  history.sourceApps
    .map((a) => ({ value: a.app || a.appName, label: a.appName || a.app, count: a.count }))
    .filter((a) => a.value),
)

const appSelectOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('history.filter.allApps') },
  ...sourceAppOptions.value.map((a) => ({
    value: a.value,
    label: a.label,
    meta: formatNumber(a.count),
  })),
])

// ----- more menu -----
const menu = ref<{ x: number; y: number } | null>(null)
const clearOpen = ref(false)
const stackPopover = ref<InstanceType<typeof PasteStackPopover> | null>(null)
const contentSelect = ref<{ close: () => void } | null>(null)
const appSelect = ref<{ close: () => void } | null>(null)

const menuEntries = computed<ContextMenuEntry[]>(() => [
  { label: t('history.actions.refresh'), icon: RefreshCw, action: () => history.refresh({ keepLoaded: true }) },
  { label: t('history.actions.clearHistory'), icon: Trash2, danger: true, separated: true, action: () => (clearOpen.value = true) },
])

// The menu closes on outside mousedown (before this click fires); remember when, so a click on
// the "more" button while open acts as a toggle instead of reopening it.
let menuClosedAt = 0
function closeMenu() {
  menu.value = null
  menuClosedAt = performance.now()
}
function openMenu(e: MouseEvent) {
  if (performance.now() - menuClosedAt < 300) return
  const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
  menu.value = { x: r.right - 192, y: r.bottom + 4 }
}

defineExpose({
  focusSearch(select = false) {
    searchInput.value?.focus()
    if (select) searchInput.value?.select()
  },
  searchInput,
  searchText,
  clearSearch,
  closePopovers() {
    menu.value = null
    stackPopover.value?.close()
    contentSelect.value?.close()
    appSelect.value?.close()
  },
})
</script>

<template>
  <div class="shrink-0 space-y-2 border-b border-line px-3 pt-3 pb-2">
    <div class="flex items-center gap-1.5">
      <div class="relative min-w-0 flex-1">
        <Search class="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-subtle" />
        <input
          ref="searchInput"
          v-model="searchText"
          type="text"
          spellcheck="false"
          autocomplete="off"
          class="input h-9 pr-8 pl-8 text-sm"
          :placeholder="t('history.search.placeholder', { shortcut: `${modKey()}F` })"
        />
        <button
          v-if="searchText"
          type="button"
          tabindex="-1"
          class="absolute top-1/2 right-1.5 flex size-6 -translate-y-1/2 items-center justify-center rounded text-subtle hover:bg-hover hover:text-fg"
          :title="t('common.actions.clear')"
          @mousedown.prevent
          @click="clearSearch"
        >
          <X class="size-3.5" />
        </button>
      </div>
      <PasteStackPopover ref="stackPopover" />
      <button type="button" class="btn btn-ghost btn-icon text-muted" :title="t('history.actions.more')" @click="openMenu">
        <Ellipsis class="size-4" />
      </button>
    </div>

    <div class="flex items-center gap-1.5">
      <Segmented v-model="history.scope" :options="scopeOptions" size="sm" />
      <Select
        ref="contentSelect"
        v-model="history.contentFilter"
        :options="contentTopOptions"
        :groups="contentGroups"
        :icon="ListFilter"
        :active="!!history.contentFilter"
        :title="t('history.filter.allContent')"
        :min-menu-width="168"
        size="sm"
        class="w-36 shrink"
      />
      <Select
        v-if="sourceAppOptions.length"
        ref="appSelect"
        v-model="history.sourceApp"
        :options="appSelectOptions"
        :active="!!history.sourceApp"
        :title="t('history.filter.sourceApp')"
        :min-menu-width="180"
        size="sm"
        class="w-32 min-w-0 shrink"
      />
      <span class="ml-auto shrink-0 pl-1 text-[0.6875rem] text-subtle">
        {{ t('common.units.items', { n: formatNumber(history.total) }, history.total) }}
      </span>
    </div>

    <ContextMenu v-if="menu" :x="menu.x" :y="menu.y" :entries="menuEntries" @close="closeMenu" />
    <ClearHistoryDialog v-model:open="clearOpen" />
  </div>
</template>
