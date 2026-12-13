<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { Ban, Check, ChevronDown } from 'lucide-vue-next'
import type { CommandKind } from '@/api'
import CommandIcon from './CommandIcon.vue'
import PopoverMenu from './PopoverMenu.vue'
import { NAMED_ICONS } from './commandMeta'

/**
 * Icon field for commands and folders: a trigger showing the current icon, and a popover with a
 * matrix of the available glyphs (plus a free-text field for emoji or a typed icon name).
 * Stores the lucide name ("braces") or the emoji itself in `modelValue`.
 */
const props = defineProps<{
  kind?: CommandKind
  fallback?: Component
  /** id for the trigger button, so an external <label for> focuses it. */
  id?: string
}>()
const model = defineModel<string>({ default: '' })
const { t } = useI18n()

const query = ref('')
const names = computed(() => Object.keys(NAMED_ICONS))
const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q ? names.value.filter((n) => n.includes(q)) : names.value
})

/** The typed/emoji value, kept in a local field so the matrix and the text field stay in sync. */
const custom = computed({
  get: () => model.value,
  set: (v: string) => (model.value = v),
})

function pick(name: string, close: () => void) {
  model.value = model.value === name ? '' : name
  close()
}
</script>

<template>
  <PopoverMenu width="17.5rem">
    <template #trigger="{ toggle }">
      <button
        :id="props.id"
        type="button"
        class="flex w-full items-center gap-2 rounded-md border border-line bg-surface px-2 py-1.5 text-left text-sm hover:bg-hover"
        @click="toggle"
      >
        <span class="flex size-6 shrink-0 items-center justify-center rounded text-base text-accent">
          <CommandIcon :icon="model" :kind="props.kind" :fallback="props.fallback" />
        </span>
        <span class="min-w-0 flex-1 truncate text-[0.8125rem]" :class="model ? 'text-fg' : 'text-subtle'">
          {{ model || t('commands.iconPicker.none') }}
        </span>
        <ChevronDown class="size-3.5 shrink-0 text-subtle" />
      </button>
    </template>
    <template #default="{ close }">
      <div class="flex flex-col gap-2">
        <input
          v-model="query"
          class="input"
          :placeholder="t('commands.iconPicker.search')"
          @keydown.stop
        />
        <div class="grid max-h-56 grid-cols-8 gap-1 overflow-y-auto pr-0.5">
          <button
            v-for="name in filtered"
            :key="name"
            type="button"
            data-menu-item
            class="flex aspect-square items-center justify-center rounded-md text-[0.9375rem] hover:bg-hover focus:bg-hover focus:outline-none"
            :class="model === name ? 'bg-accent-soft text-accent' : 'text-fg'"
            :title="name"
            :aria-label="name"
            :aria-pressed="model === name"
            @click="pick(name, close)"
          >
            <component :is="NAMED_ICONS[name]" class="size-4" />
          </button>
          <p v-if="!filtered.length" class="col-span-8 py-3 text-center text-xs text-muted">
            {{ t('commands.iconPicker.noMatch') }}
          </p>
        </div>
        <div class="flex items-center gap-2 border-t border-line pt-2">
          <input
            v-model="custom"
            class="input"
            maxlength="4"
            :placeholder="t('commands.iconPicker.custom')"
            @keydown.stop
          />
          <button
            type="button"
            class="btn btn-ghost btn-icon btn-sm shrink-0 text-muted"
            :title="t('commands.iconPicker.clear')"
            @click="custom = ''"
          >
            <Ban class="size-3.5" />
          </button>
          <button type="button" class="btn btn-sm shrink-0" @click="close">
            <Check class="size-3.5" />{{ t('common.actions.done') }}
          </button>
        </div>
      </div>
    </template>
  </PopoverMenu>
</template>
