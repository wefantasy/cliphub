<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { FolderPlus, Folder, Inbox, Layers, Pencil, Pin, Trash2 } from 'lucide-vue-next'
import type { CommandFolder } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useUiStore } from '@/stores/ui'
import CommandIcon from './CommandIcon.vue'
import FolderDialog from './FolderDialog.vue'
import { folderFilterOf, type FolderFilter } from './commandMeta'

const { t } = useI18n()
const store = useCommandsStore()
const ui = useUiStore()

const dialogOpen = ref(false)
const editing = ref<CommandFolder | null>(null)

const draggingCmd = computed(() => (store.draggingId ? store.commands.find((c) => c.id === store.draggingId) ?? null : null))
const isDragging = computed(() => !!draggingCmd.value)
const sourceFolderId = computed(() => {
  const fid = draggingCmd.value?.folderId
  return fid && store.folderById.has(fid) ? fid : ''
})

function canDropInto(folderId: string) {
  return !draggingCmd.value || sourceFolderId.value !== folderId
}

/** Computes mutually exclusive row classes for idle, drag-ready, drag-over, and drop-flash states. */
function folderRowClass(active: boolean, folderId: string | null): string {
  if (folderId !== null && store.dropTarget === folderId) {
    return 'translate-x-1 scale-[1.02] bg-accent-soft text-accent outline-1 -outline-offset-1 outline-solid outline-accent shadow-xs'
  }
  const base = active ? 'bg-accent-soft text-accent' : isDragging.value ? 'text-fg' : 'text-fg hover:bg-hover'
  if (folderId !== null && store.justDroppedFolder === folderId) return `${base} animate-drop-pop`
  if (!isDragging.value) return base
  if (folderId !== null && canDropInto(folderId)) {
    return `${active ? 'bg-accent-soft text-accent' : 'bg-surface/60 text-fg'} outline-1 -outline-offset-1 outline-dashed outline-line-strong/80`
  }
  return `${base} opacity-45`
}

const builtins: { id: FolderFilter; icon: Component; key: string; count: () => number }[] = [
  { id: 'all', icon: Layers, key: 'all', count: () => store.counts.all },
  { id: 'pinned', icon: Pin, key: 'pinned', count: () => store.counts.pinned },
  { id: 'uncategorized', icon: Inbox, key: 'uncategorized', count: () => store.counts.uncategorized },
]

function create() {
  editing.value = null
  dialogOpen.value = true
}
function edit(f: CommandFolder) {
  editing.value = f
  dialogOpen.value = true
}
async function remove(f: CommandFolder) {
  const ok = await ui.confirm({
    title: t('common.confirm.deleteTitle', { name: f.name }),
    message: t('commands.folders.deleteMessage'),
    confirmText: t('common.actions.delete'),
    danger: true,
  })
  if (ok) await store.deleteFolder(f.id)
}
function onSaved(f: CommandFolder) {
  if (!editing.value) store.folderFilter = folderFilterOf(f.id)
}

defineExpose({ create, edit, remove })
</script>

<template>
  <aside
    class="flex w-48 shrink-0 flex-col border-r border-line transition-colors duration-200"
    :class="isDragging ? 'bg-accent-soft/40' : 'bg-surface/40'"
  >
    <div class="flex items-center justify-between px-3 pb-1 pt-3">
      <span class="panel-title truncate transition-colors duration-150" :class="isDragging ? 'text-accent' : ''">
        {{ isDragging ? t('commands.folders.dropHint') : t('commands.folders.title') }}
      </span>
      <button class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('commands.folders.new')" @click="create">
        <FolderPlus class="size-3.5" />
      </button>
    </div>
    <nav class="min-h-0 flex-1 space-y-0.5 overflow-y-auto overflow-x-hidden px-2 pb-3">
      <button
        v-for="b in builtins"
        :key="b.id"
        class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-[0.8125rem] transition-all duration-150 ease-out compact:py-1"
        :class="folderRowClass(store.folderFilter === b.id, b.id === 'uncategorized' ? '' : null)"
        :data-drop-folder="b.id === 'uncategorized' ? '' : undefined"
        :data-drop-label="b.id === 'uncategorized' ? t('commands.folders.uncategorized') : undefined"
        @click="store.folderFilter = b.id"
      >
        <component
          :is="b.icon"
          class="size-3.5 shrink-0 transition-transform duration-150"
          :class="b.id === 'uncategorized' && store.dropTarget === '' ? 'scale-115 -rotate-6 opacity-100' : 'opacity-80'"
        />
        <span class="min-w-0 flex-1 truncate">{{ t('commands.folders.' + b.key) }}</span>
        <span
          v-if="b.id === 'uncategorized' && store.dropTarget === ''"
          class="inline-flex h-4 shrink-0 items-center rounded bg-accent px-1 text-[0.625rem] font-semibold leading-none text-on-accent"
        >+1</span>
        <span
          v-else
          class="text-xs transition-colors"
          :class="b.id === 'uncategorized' && store.justDroppedFolder === '' ? 'font-semibold text-success' : 'text-subtle'"
        >{{ b.count() }}</span>
      </button>

      <div v-if="store.folders.length" class="mx-2 my-2 border-t border-line" />

      <div
        v-for="f in store.folders"
        :key="f.id"
        class="group flex w-full items-center rounded-md text-[0.8125rem] transition-all duration-150 ease-out"
        :class="folderRowClass(store.folderFilter === folderFilterOf(f.id), f.id)"
        :data-drop-folder="f.id"
        :data-drop-label="f.name"
      >
        <button
          class="flex min-w-0 flex-1 items-center gap-2 px-2 py-1.5 text-left compact:py-1"
          :title="f.name"
          @click="store.folderFilter = folderFilterOf(f.id)"
          @dblclick="edit(f)"
        >
          <span
            class="relative flex size-3.5 shrink-0 items-center justify-center text-[0.8125rem] transition-transform duration-150"
            :class="store.dropTarget === f.id ? 'scale-115 -rotate-6' : ''"
          >
            <CommandIcon :icon="f.icon" :fallback="Folder" :style="f.color ? { color: f.color } : undefined" />
          </span>
          <span class="min-w-0 flex-1 truncate">{{ f.name }}</span>
          <span
            v-if="store.dropTarget === f.id"
            class="inline-flex h-4 shrink-0 items-center rounded bg-accent px-1 text-[0.625rem] font-semibold leading-none text-on-accent"
          >+1</span>
          <template v-else>
            <span
              v-if="f.color"
              class="size-1.5 shrink-0 rounded-full"
              :class="isDragging ? '' : 'group-hover:hidden'"
              :style="{ backgroundColor: f.color }"
            />
            <span
              class="text-xs transition-colors"
              :class="[isDragging ? '' : 'group-hover:hidden', store.justDroppedFolder === f.id ? 'font-semibold text-success' : 'text-subtle']"
            >{{ store.counts.byFolder.get(f.id) ?? 0 }}</span>
          </template>
        </button>
        <span v-if="!isDragging" class="hidden shrink-0 items-center pr-1 group-hover:flex">
          <button class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('commands.folders.edit')" @click="edit(f)">
            <Pencil class="size-3" />
          </button>
          <button class="btn btn-ghost btn-icon btn-xs text-muted hover:text-danger" :title="t('commands.folders.delete')" @click="remove(f)">
            <Trash2 class="size-3" />
          </button>
        </span>
      </div>
    </nav>
    <FolderDialog v-model:open="dialogOpen" :folder="editing" @saved="onSaved" />
  </aside>
</template>
