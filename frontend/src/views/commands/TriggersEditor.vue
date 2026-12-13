<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, Trash2 } from 'lucide-vue-next'
import { CONTENT_TYPES, TRIGGER_TYPES, type Command, type ContentType, type TriggerRule, type TriggerType } from '@/api'
import Toggle from '@/components/ui/Toggle.vue'
import Select from '@/components/ui/Select.vue'
import TagInput from '@/components/ui/TagInput.vue'
import HotkeyInput from '@/components/ui/HotkeyInput.vue'
import { TRIGGER_ICONS, newTrigger } from './commandMeta'
import type { EditorIssues } from './editorValidation'

/** Edits cmd.triggers: hotkey, clipboard_change, keyword_rewrite and manual rules. */
const props = defineProps<{ draft: Command; issues: EditorIssues }>()
const { t } = useI18n()

const triggers = computed(() => props.draft.triggers ?? [])
const triggerTypeOptions = computed(() =>
  TRIGGER_TYPES.map((tt) => ({ value: tt, label: t('commands.triggers.type.' + tt), icon: TRIGGER_ICONS[tt] })),
)

function add(type: TriggerType) {
  props.draft.triggers = [...triggers.value, newTrigger(type)]
}
function remove(id: string) {
  props.draft.triggers = triggers.value.filter((r) => r.id !== id)
}
function toggleContentType(rule: TriggerRule, ct: ContentType) {
  const list = rule.contentTypes ?? []
  rule.contentTypes = list.includes(ct) ? list.filter((c) => c !== ct) : [...list, ct]
}
const msg = (key: string) => props.issues[key]
</script>

<template>
  <div class="flex flex-col gap-3">
    <p class="hint">{{ t('commands.triggers.intro') }}</p>
    <p v-if="!draft.enabled && triggers.length" class="rounded-md bg-warning-soft px-2.5 py-1.5 text-xs text-warning">
      {{ t('commands.triggers.commandDisabled') }}
    </p>

    <div v-for="rule in triggers" :key="rule.id" class="card p-3" :class="rule.enabled ? '' : 'opacity-70'">
      <div class="flex items-center gap-2">
        <component :is="TRIGGER_ICONS[rule.type]" class="size-4 shrink-0 text-muted" />
        <Select v-model="rule.type" :options="triggerTypeOptions" size="sm" class="w-auto min-w-36" />
        <label class="ml-auto flex items-center gap-2 text-xs text-muted">
          {{ t('commands.triggers.enabled') }}
          <Toggle v-model="rule.enabled" size="sm" />
        </label>
        <button type="button" class="btn btn-ghost btn-icon btn-xs text-muted hover:text-danger" :title="t('common.actions.remove')" @click="remove(rule.id)">
          <Trash2 class="size-3.5" />
        </button>
      </div>
      <p class="hint mt-1.5">{{ t('commands.triggers.hint.' + rule.type) }}</p>

      <div v-if="rule.type === 'hotkey'" class="mt-2 max-w-xs">
        <HotkeyInput v-model="rule.hotkey" />
        <p v-if="msg(`trigger:${rule.id}:hotkey`)" class="mt-1 text-xs text-warning">{{ t(msg(`trigger:${rule.id}:hotkey`)!.message) }}</p>
      </div>

      <div v-else-if="rule.type === 'clipboard_change' || rule.type === 'keyword_rewrite'" class="mt-2 grid grid-cols-1 gap-2 md:grid-cols-2">
        <div>
          <label class="label" :for="`trg-${rule.id}-kw`">{{ t('commands.triggers.keyword') }}</label>
          <input :id="`trg-${rule.id}-kw`" v-model="rule.keyword" class="input input-sm" spellcheck="false" :placeholder="t('commands.triggers.keywordPlaceholder')" />
        </div>
        <div>
          <label class="label" :for="`trg-${rule.id}-re`">{{ t('commands.triggers.pattern') }}</label>
          <input
            :id="`trg-${rule.id}-re`"
            v-model="rule.pattern"
            class="input input-sm font-mono"
            :class="msg(`trigger:${rule.id}:pattern`) ? 'border-warning' : ''"
            spellcheck="false"
            placeholder="^https?://"
          />
          <p v-if="msg(`trigger:${rule.id}:pattern`)" class="mt-1 text-xs text-warning">{{ t(msg(`trigger:${rule.id}:pattern`)!.message) }}</p>
        </div>
        <div class="md:col-span-2">
          <span class="label">{{ t('commands.triggers.contentTypes') }}</span>
          <div class="flex flex-wrap gap-1">
            <button
              v-for="ct in CONTENT_TYPES"
              :key="ct"
              type="button"
              class="badge h-6 cursor-pointer px-2"
              :class="rule.contentTypes?.includes(ct) ? 'badge-accent' : 'hover:bg-active'"
              @click="toggleContentType(rule, ct)"
            >
              {{ t('common.contentType.' + ct) }}
            </button>
          </div>
          <p class="hint mt-1">{{ t('commands.triggers.contentTypesHint') }}</p>
        </div>
        <div class="md:col-span-2">
          <span class="label">{{ t('commands.triggers.sourceApps') }}</span>
          <TagInput v-model="rule.sourceApps" :placeholder="t('commands.triggers.sourceAppsPlaceholder')" />
        </div>
        <label v-if="rule.type === 'keyword_rewrite'" class="flex items-center gap-2 text-xs text-muted md:col-span-2">
          <Toggle v-model="rule.autoPaste" size="sm" />{{ t('commands.triggers.autoPasteLabel') }}
        </label>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-1.5">
      <span class="text-xs text-muted">{{ t('commands.triggers.add') }}</span>
      <button v-for="tt in TRIGGER_TYPES" :key="tt" type="button" class="btn btn-xs" @click="add(tt)">
        <Plus class="size-3" />{{ t('commands.triggers.type.' + tt) }}
      </button>
    </div>
  </div>
</template>
