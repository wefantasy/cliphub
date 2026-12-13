<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Layers, ListEnd, Trash2 } from 'lucide-vue-next'
import { useHistoryStore } from '@/stores/history'
import { useUiStore } from '@/stores/ui'
import EmptyState from '@/components/ui/EmptyState.vue'
import { itemIcon, itemText } from './clipMeta'

/** Toolbar button with a count badge that opens the paste-stack popover. */
const { t } = useI18n()
const history = useHistoryStore()
const ui = useUiStore()

const open = ref(false)
const root = ref<HTMLElement | null>(null)
const busy = ref(false)

watch(open, (v) => {
  if (v) {
    history.loadStack()
    document.addEventListener('mousedown', onOutside, true)
    document.addEventListener('keydown', onKeydown, true)
  } else {
    removeListeners()
  }
})
onBeforeUnmount(removeListeners)

function removeListeners() {
  document.removeEventListener('mousedown', onOutside, true)
  document.removeEventListener('keydown', onKeydown, true)
}
function onOutside(e: MouseEvent) {
  if (root.value && !root.value.contains(e.target as Node)) open.value = false
}
function onKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape' && ui.modalDepth === 0) {
    e.preventDefault()
    e.stopPropagation()
    open.value = false
  }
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

async function clear() {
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
      class="absolute top-full right-0 z-40 mt-1.5 flex max-h-[min(26rem,calc(100vh-8rem))] w-80 flex-col overflow-hidden rounded-xl border border-line bg-elevated shadow-[var(--shadow-pop)]"
    >
      <header class="shrink-0 border-b border-line px-3 py-2.5">
        <h3 class="text-sm font-semibold">{{ t('history.stack.title') }}</h3>
        <p class="hint mt-0.5">{{ t('history.stack.description') }}</p>
      </header>
      <ol v-if="history.stack.length" class="min-h-0 flex-1 overflow-auto p-1">
        <li
          v-for="(item, i) in history.stack"
          :key="`${item.id}-${i}`"
          class="flex items-center gap-2 rounded-md px-2 py-1.5"
          :class="i === 0 ? 'bg-accent-soft' : ''"
        >
          <span class="w-4 shrink-0 text-right text-[0.6875rem] text-subtle">{{ i + 1 }}</span>
          <component :is="itemIcon(item)" class="size-3.5 shrink-0 text-subtle" />
          <span class="min-w-0 flex-1 truncate text-[0.8125rem]">
            {{ item.contentType === 'image' ? t('common.contentType.image') : itemText(item) }}
          </span>
        </li>
      </ol>
      <EmptyState v-else :icon="Layers" :title="t('history.stack.empty')" class="py-6" />
      <footer class="flex shrink-0 items-center justify-end gap-2 border-t border-line px-3 py-2">
        <button class="btn btn-sm btn-ghost" :disabled="!history.stack.length" @click="clear">
          <Trash2 class="size-3.5" />
          {{ t('history.stack.clear') }}
        </button>
        <button class="btn btn-sm btn-primary" :disabled="!history.stack.length || busy" @click="popNext">
          <ListEnd class="size-3.5" />
          {{ t('history.stack.popNext') }}
        </button>
      </footer>
    </div>
  </div>
</template>
