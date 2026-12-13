<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { TriggerRule } from '@/api'
import HotkeyDisplay from '@/components/ui/HotkeyDisplay.vue'
import { TRIGGER_ICONS } from './commandMeta'

/** Read-only one-row description of a trigger rule (detail pane). */
defineProps<{ rule: TriggerRule }>()
const { t } = useI18n()
</script>

<template>
  <div class="flex flex-wrap items-center gap-1.5 rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs" :class="rule.enabled ? '' : 'opacity-60'">
    <component :is="TRIGGER_ICONS[rule.type]" class="size-3.5 shrink-0 text-muted" />
    <span class="font-medium">{{ t('commands.triggers.type.' + rule.type) }}</span>
    <template v-if="rule.type === 'hotkey'">
      <HotkeyDisplay v-if="rule.hotkey" :hotkey="rule.hotkey" />
      <span v-else class="text-warning">{{ t('commands.triggers.noHotkey') }}</span>
    </template>
    <template v-else-if="rule.type !== 'manual'">
      <span v-if="rule.keyword" class="badge font-mono">{{ t('commands.triggers.keyword') }}: {{ rule.keyword }}</span>
      <span v-if="rule.pattern" class="badge max-w-full truncate font-mono" :title="rule.pattern">/{{ rule.pattern }}/</span>
      <span v-for="ct in rule.contentTypes ?? []" :key="ct" class="badge">{{ t('common.contentType.' + ct) }}</span>
      <span v-for="app in rule.sourceApps ?? []" :key="app" class="badge">{{ app }}</span>
      <span v-if="!rule.keyword && !rule.pattern && !rule.contentTypes?.length && !rule.sourceApps?.length" class="text-subtle">
        {{ t('commands.triggers.anyClipboard') }}
      </span>
      <span v-if="rule.type === 'keyword_rewrite' && rule.autoPaste" class="badge badge-accent">{{ t('commands.triggers.autoPaste') }}</span>
    </template>
    <span v-if="!rule.enabled" class="badge ml-auto">{{ t('common.state.disabled') }}</span>
  </div>
</template>
