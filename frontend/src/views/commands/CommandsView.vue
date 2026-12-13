<script setup lang="ts">
import { computed, onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Download, FolderPlus, Pencil, Search, SearchX, SquareTerminal, Trash2, Upload, X, MousePointerClick } from 'lucide-vue-next'
import { COMMAND_KINDS, onBackendEvent, type Command, type CommandKind } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import { deepClone } from '@/utils/format'
import { isEditableTarget, isModPressed, modKey } from '@/utils/hotkey'
import Segmented from '@/components/ui/Segmented.vue'
import Select, { type SelectOption } from '@/components/ui/Select.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import Spinner from '@/components/ui/Spinner.vue'
import FolderSidebar from './FolderSidebar.vue'
import CommandList from './CommandList.vue'
import CommandDetail from './CommandDetail.vue'
import CommandEditor from './CommandEditor.vue'
import LogsPanel from './LogsPanel.vue'
import ExportDialog from './ExportDialog.vue'
import ImportDialog from './ImportDialog.vue'
import NewCommandMenu from './NewCommandMenu.vue'
import CommandIcon from './CommandIcon.vue'
import {
  COMMAND_EXAMPLES,
  KIND_ICONS,
  duplicateDraft,
  folderFilterOf,
  newCommandDraft,
  toDraft,
  type CommandExample,
  type FolderFilter,
} from './commandMeta'

const { t } = useI18n()
const store = useCommandsStore()
const settings = useSettingsStore()
const ui = useUiStore()

type Mode = 'library' | 'logs'
const mode = ref<Mode>('library')
const modeOptions = computed(() => [
  { value: 'library' as Mode, label: t('commands.toolbar.library') },
  { value: 'logs' as Mode, label: t('commands.toolbar.logs') },
])

const searchEl = ref<HTMLInputElement | null>(null)
const sidebar = ref<InstanceType<typeof FolderSidebar> | null>(null)
const list = ref<InstanceType<typeof CommandList> | null>(null)
const editor = ref<InstanceType<typeof CommandEditor> | null>(null)
const exportOpen = ref(false)
const importOpen = ref(false)

const currentFolder = computed(() =>
  store.folderFilter.startsWith('folder:') ? store.folderById.get(store.folderFilter.slice('folder:'.length)) : undefined,
)
const folderFilterOptions = computed<SelectOption<FolderFilter>[]>(() => [
  { value: 'all', label: t('commands.folders.all'), meta: store.counts.all },
  { value: 'pinned', label: t('commands.folders.pinned'), meta: store.counts.pinned },
  { value: 'uncategorized', label: t('commands.folders.uncategorized'), meta: store.counts.uncategorized },
  ...store.folders.map((f) => ({
    value: folderFilterOf(f.id),
    label: f.name,
    meta: store.counts.byFolder.get(f.id) ?? 0,
  })),
])
const libraryEmpty = computed(() => store.loaded && store.commands.length === 0)

// Keep a valid selection inside the visible list.
watch(
  () => store.visible,
  (rows) => {
    if (!rows.some((c) => c.id === store.selectedId)) store.selectedId = rows[0]?.id ?? null
  },
  { immediate: true },
)

// ----- actions -----
function openNew(kind: CommandKind, name = '') {
  const draft = newCommandDraft(kind, { folderId: currentFolder.value?.id, os: settings.platform.os })
  draft.name = name
  if (store.folderFilter === 'pinned') draft.pinned = true
  mode.value = 'library'
  editor.value?.open(draft)
}
function openExample(ex: CommandExample) {
  const draft = newCommandDraft(ex.kind, { folderId: currentFolder.value?.id, os: settings.platform.os })
  draft.name = t(`commands.examples.${ex.id}.name`)
  draft.description = t(`commands.examples.${ex.id}.description`)
  draft.icon = ex.icon
  ex.apply(draft)
  editor.value?.open(draft)
}
function edit(cmd: Command | null) {
  if (cmd) editor.value?.open(toDraft(cmd))
}
function duplicate(cmd: Command) {
  editor.value?.open(duplicateDraft(deepClone(cmd), t('commands.detail.copyName', { name: cmd.name })))
}
function run(cmd: Command | null) {
  if (cmd) store.run(cmd)
}
function onSaved(cmd: Command) {
  store.selectedId = cmd.id
  if (!store.visible.some((c) => c.id === cmd.id)) {
    // Make the saved command visible (e.g. created in another folder or hidden by search).
    store.query = ''
    store.folderFilter = 'all'
    store.selectedId = cmd.id
  }
}
function focusSearch() {
  searchEl.value?.focus()
  searchEl.value?.select()
}
function moveSelection(delta: number) {
  const rows = store.visible
  if (!rows.length) return
  const idx = rows.findIndex((c) => c.id === store.selectedId)
  const next = idx < 0 ? 0 : Math.min(rows.length - 1, Math.max(0, idx + delta))
  store.selectedId = rows[next].id
  list.value?.scrollToSelected()
}

// ----- keyboard (document-level, see BRIEF) -----
function onKeydown(e: KeyboardEvent) {
  if (e.defaultPrevented || ui.modalDepth > 0 || e.isComposing || e.keyCode === 229) return
  const inSearch = e.target === searchEl.value
  const editable = isEditableTarget(e.target) && !inSearch
  const mod = isModPressed(e) && !e.altKey && !e.shiftKey

  if (mod && e.key.toLowerCase() === 'n') {
    e.preventDefault()
    openNew('snippet')
    return
  }
  if (mode.value !== 'library') return
  if (mod && e.key.toLowerCase() === 'f') {
    e.preventDefault()
    focusSearch()
    return
  }
  if (mod && e.key.toLowerCase() === 'e') {
    if (!store.selected) return
    e.preventDefault()
    edit(store.selected)
    return
  }
  if (editable || isModPressed(e) || e.altKey) return
  switch (e.key) {
    case 'ArrowDown':
    case 'ArrowUp':
      e.preventDefault()
      moveSelection(e.key === 'ArrowDown' ? 1 : -1)
      break
    case 'Enter':
      if ((e.target as HTMLElement | null)?.tagName === 'BUTTON') return
      if (!store.selected) return
      e.preventDefault()
      run(store.selected)
      break
    case 'Escape':
      if (store.query) {
        e.preventDefault()
        store.query = ''
      }
      break
  }
}

let listening = false
function listen(on: boolean) {
  if (on === listening) return
  listening = on
  if (on) document.addEventListener('keydown', onKeydown)
  else document.removeEventListener('keydown', onKeydown)
}

onActivated(() => {
  listen(true)
  if (mode.value === 'logs') store.loadLogs()
  store.load()
  // Command palette: the ToggleCommandPalette hotkey navigates here — be ready to type.
  if (mode.value === 'library') requestAnimationFrame(focusSearch)
})
onDeactivated(() => listen(false))
onBeforeUnmount(() => listen(false))

watch(mode, (m) => {
  if (m === 'library') requestAnimationFrame(focusSearch)
})

// Palette hotkey while this tab is already active: no activation happens, so refocus here.
onBackendEvent('navigate:tab', (tab) => {
  if (tab !== 'commands' || !listening || ui.modalDepth > 0) return
  mode.value = 'library'
  requestAnimationFrame(focusSearch)
})
</script>

<template>
  <div class="flex flex-col overflow-hidden">
    <!-- Toolbar -->
    <header class="flex shrink-0 items-center gap-2 border-b border-line px-4 py-2">
      <h1 class="mr-1 text-sm font-semibold">{{ t('common.nav.commands') }}</h1>
      <Segmented v-model="mode" size="sm" :options="modeOptions" />
      <div class="ml-auto flex items-center gap-1.5">
        <button class="btn btn-sm btn-ghost" :title="t('common.actions.import')" @click="importOpen = true">
          <Upload class="size-3.5" /><span class="hidden lg:inline">{{ t('common.actions.import') }}</span>
        </button>
        <button class="btn btn-sm btn-ghost" :title="t('common.actions.export')" @click="exportOpen = true">
          <Download class="size-3.5" /><span class="hidden lg:inline">{{ t('common.actions.export') }}</span>
        </button>
        <NewCommandMenu @create="openNew" />
      </div>
    </header>

    <!-- Library -->
    <div v-show="mode === 'library'" class="flex min-h-0 flex-1">
      <div class="hidden lg:flex">
        <FolderSidebar ref="sidebar" />
      </div>

      <!-- List column -->
      <section class="flex w-64 shrink-0 flex-col border-r border-line lg:w-72">
        <div class="shrink-0 space-y-1.5 p-2">
          <div class="relative">
            <Search class="pointer-events-none absolute left-2.5 top-1/2 size-3.5 -translate-y-1/2 text-subtle" />
            <input
              ref="searchEl"
              v-model="store.query"
              class="input pl-8 pr-14"
              :placeholder="t('commands.list.searchPlaceholder')"
              spellcheck="false"
              autocomplete="off"
            />
            <button
              v-if="store.query"
              class="btn btn-ghost btn-icon btn-xs absolute right-1 top-1/2 -translate-y-1/2 text-muted"
              :title="t('common.actions.clear')"
              @click="store.query = ''; focusSearch()"
            >
              <X class="size-3.5" />
            </button>
            <span v-else class="kbd pointer-events-none absolute right-2 top-1/2 -translate-y-1/2">{{ modKey() }}F</span>
          </div>
          <!-- Narrow layout: folder dropdown replaces the sidebar -->
          <div class="flex items-center gap-1 lg:hidden">
            <Select v-model="store.folderFilter" :options="folderFilterOptions" size="sm" class="min-w-0 flex-1" />
            <template v-if="currentFolder">
              <button class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('commands.folders.edit')" @click="sidebar?.edit(currentFolder)">
                <Pencil class="size-3" />
              </button>
              <button class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('commands.folders.delete')" @click="sidebar?.remove(currentFolder)">
                <Trash2 class="size-3" />
              </button>
            </template>
            <button class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('commands.folders.new')" @click="sidebar?.create()">
              <FolderPlus class="size-3.5" />
            </button>
          </div>
        </div>

        <div v-if="store.loading && !store.loaded" class="flex justify-center py-10"><Spinner /></div>
        <template v-else-if="!libraryEmpty">
          <CommandList v-if="store.visible.length" ref="list" @run="run" />
          <EmptyState
            v-else-if="store.query"
            :icon="SearchX"
            :title="t('commands.list.noResults')"
            :description="t('commands.list.noResultsHint', { query: store.query })"
          >
            <div class="flex flex-col items-center gap-1.5">
              <button class="btn btn-sm" @click="store.query = ''; focusSearch()">{{ t('commands.list.clearSearch') }}</button>
              <button class="btn btn-sm btn-ghost text-accent" @click="openNew('snippet', store.query.trim())">
                {{ t('commands.list.createNamed', { name: store.query.trim() }) }}
              </button>
            </div>
          </EmptyState>
          <EmptyState v-else :icon="SquareTerminal" :title="t('commands.list.folderEmpty')">
            <button class="btn btn-sm" @click="openNew('snippet')">{{ t('commands.toolbar.new') }}</button>
          </EmptyState>
        </template>
        <div class="shrink-0 truncate border-t border-line px-3 py-1.5 text-[0.6875rem] text-subtle">
          {{ t('commands.list.keyHint', { mod: modKey() }) }}
        </div>
      </section>

      <!-- Detail / empty library -->
      <section class="flex min-w-0 flex-1 flex-col">
        <div v-if="libraryEmpty" class="min-h-0 flex-1 overflow-y-auto">
          <EmptyState :icon="SquareTerminal" :title="t('commands.empty.title')" :description="t('commands.empty.description')">
            <div class="flex flex-col items-center gap-4">
              <div class="flex flex-wrap justify-center gap-1.5">
                <button v-for="k in COMMAND_KINDS" :key="k" class="btn btn-sm" @click="openNew(k)">
                  <component :is="KIND_ICONS[k]" class="size-3.5" />{{ t('commands.kind.' + k) }}
                </button>
              </div>
              <div class="w-full max-w-md text-left">
                <div class="panel-title mb-1.5 text-center">{{ t('commands.empty.ideas') }}</div>
                <button
                  v-for="ex in COMMAND_EXAMPLES"
                  :key="ex.id"
                  class="flex w-full items-start gap-2.5 rounded-md px-2.5 py-2 text-left hover:bg-hover"
                  @click="openExample(ex)"
                >
                  <CommandIcon :icon="ex.icon" :kind="ex.kind" class="mt-0.5 text-accent" />
                  <span class="min-w-0">
                    <span class="block text-[0.8125rem] font-medium">{{ t(`commands.examples.${ex.id}.name`) }}</span>
                    <span class="block text-xs text-muted">{{ t(`commands.examples.${ex.id}.description`) }}</span>
                  </span>
                </button>
              </div>
            </div>
          </EmptyState>
        </div>
        <CommandDetail
          v-else-if="store.selected"
          :key="store.selected.id"
          :cmd="store.selected"
          @run="run(store.selected)"
          @edit="edit(store.selected)"
          @duplicate="store.selected && duplicate(store.selected)"
        />
        <EmptyState v-else-if="store.loaded" :icon="MousePointerClick" :title="t('commands.detail.noSelection')" />
      </section>
    </div>

    <!-- Logs -->
    <LogsPanel v-if="mode === 'logs'" />

    <CommandEditor ref="editor" @saved="onSaved" />
    <ExportDialog v-model:open="exportOpen" />
    <ImportDialog v-model:open="importOpen" />
  </div>
</template>
