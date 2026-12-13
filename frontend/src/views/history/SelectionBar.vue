<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Layers, Merge, Trash2, X } from 'lucide-vue-next'
import { useHistoryStore } from '@/stores/history'
import Select from '@/components/ui/Select.vue'
import { useClipActions } from './useClipActions'

type SeparatorChoice = 'newline' | 'space' | 'comma' | 'tab' | 'custom'

const SEPARATORS: Record<Exclude<SeparatorChoice, 'custom'>, string> = {
  newline: '\n',
  space: ' ',
  comma: ', ',
  tab: '\t',
}

const { t } = useI18n()
const history = useHistoryStore()
const actions = useClipActions()

const choice = ref<SeparatorChoice>('newline')
const custom = ref('')
const choices: SeparatorChoice[] = ['newline', 'space', 'comma', 'tab', 'custom']
const choiceOptions = computed(() => choices.map((c) => ({ value: c, label: t('history.separators.' + c) })))

/** Custom separators accept the escapes \n and \t. */
const separator = computed(() =>
  choice.value === 'custom' ? custom.value.replace(/\\n/g, '\n').replace(/\\t/g, '\t') : SEPARATORS[choice.value],
)
const ids = computed(() => history.selectedItems.map((i) => i.id))
</script>

<template>
  <div class="flex shrink-0 flex-wrap items-center gap-2 border-b border-line bg-accent-soft px-3 py-1.5">
    <span class="text-xs font-medium text-accent">{{ t('history.selection.count', { n: ids.length }) }}</span>
    <div class="ml-auto flex flex-wrap items-center gap-1.5">
      <label class="flex items-center gap-1.5 text-xs text-muted">
        {{ t('history.selection.separator') }}
        <Select v-model="choice" :options="choiceOptions" size="sm" class="w-auto min-w-24" />
      </label>
      <input
        v-if="choice === 'custom'"
        v-model="custom"
        class="input input-sm w-24 font-mono"
        :placeholder="t('history.selection.customPlaceholder')"
      />
      <button class="btn btn-sm btn-primary" :disabled="!ids.length" @click="actions.mergeAndPaste(ids, separator)">
        <Merge class="size-3.5" />
        {{ t('history.selection.mergePaste') }}
      </button>
      <button class="btn btn-sm" :disabled="!ids.length" @click="actions.addToStack(ids)">
        <Layers class="size-3.5" />
        {{ t('history.selection.addToStack') }}
      </button>
      <button class="btn btn-sm btn-ghost text-danger" :disabled="!ids.length" @click="actions.removeSelected()">
        <Trash2 class="size-3.5" />
        {{ t('history.selection.delete') }}
      </button>
      <button class="btn btn-ghost btn-icon btn-sm text-muted" :title="t('history.selection.clear')" @click="history.clearSelection()">
        <X class="size-4" />
      </button>
    </div>
  </div>
</template>
