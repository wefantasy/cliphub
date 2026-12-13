<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ChevronDown, Plus } from 'lucide-vue-next'
import { COMMAND_KINDS, type CommandKind } from '@/api'
import { modKey } from '@/utils/hotkey'
import PopoverMenu from './PopoverMenu.vue'
import { KIND_ICONS } from './commandMeta'

/** Toolbar "New command" dropdown, one entry per command kind. */
const emit = defineEmits<{ create: [kind: CommandKind] }>()
const { t } = useI18n()

function pick(kind: CommandKind, close: () => void) {
  close()
  emit('create', kind)
}
</script>

<template>
  <PopoverMenu align="end" width="17rem">
    <template #trigger="{ toggle }">
      <button class="btn btn-primary btn-sm" @click="toggle">
        <Plus class="size-3.5" />{{ t('commands.toolbar.new') }}<ChevronDown class="size-3 opacity-80" />
      </button>
    </template>
    <template #default="{ close }">
      <button
        v-for="k in COMMAND_KINDS"
        :key="k"
        type="button"
        data-menu-item
        class="flex w-full items-start gap-2.5 rounded-md px-2 py-1.5 text-left hover:bg-hover focus:bg-hover focus:outline-none"
        @click="pick(k, close)"
      >
        <component :is="KIND_ICONS[k]" class="mt-0.5 size-4 shrink-0 text-accent" />
        <span class="min-w-0 flex-1">
          <span class="flex items-center gap-2 text-[0.8125rem] font-medium">
            {{ t('commands.kind.' + k) }}
            <span v-if="k === 'snippet'" class="ml-auto text-[0.6875rem] font-normal text-subtle">{{ modKey() }}N</span>
          </span>
          <span class="block text-[0.6875rem] text-muted">{{ t('commands.kindHint.' + k) }}</span>
        </span>
      </button>
    </template>
  </PopoverMenu>
</template>
