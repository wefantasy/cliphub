<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { ClipboardPaste, Copy, Type, ShieldAlert } from 'lucide-vue-next'
import { PASTE_BEHAVIORS, type AppSettings, type PasteBehavior } from '@/api'
import { useSettingsStore } from '@/stores/settings'
import Toggle from '@/components/ui/Toggle.vue'
import SettingsCard from './SettingsCard.vue'
import SettingsRow from './SettingsRow.vue'
import NumberField from './NumberField.vue'

defineProps<{ draft: AppSettings }>()
const { t } = useI18n()
const settingsStore = useSettingsStore()

const BEHAVIOR_ICONS: Record<PasteBehavior, Component> = {
  paste_and_hide: ClipboardPaste,
  copy_only: Copy,
  paste_plain_text: Type,
}

const needsAccessibility = computed(() => settingsStore.platform.os === 'darwin' && !settingsStore.platform.accessibilityGranted)
</script>

<template>
  <div class="space-y-6">
    <section class="space-y-2">
      <div class="px-1">
        <h3 class="panel-title">{{ t('settings.paste.behaviorTitle') }}</h3>
        <p class="hint mt-0.5">{{ t('settings.paste.behaviorHint') }}</p>
      </div>
      <div role="radiogroup" class="grid gap-2">
        <button
          v-for="b in PASTE_BEHAVIORS"
          :key="b"
          type="button"
          role="radio"
          :aria-checked="draft.paste.defaultBehavior === b"
          class="card flex flex-col items-start gap-1.5 px-3.5 py-3 text-left transition-colors"
          :class="draft.paste.defaultBehavior === b ? 'border-accent bg-accent-soft ring-1 ring-accent' : 'hover:bg-hover'"
          @click="draft.paste.defaultBehavior = b"
        >
          <span class="flex w-full items-center gap-2">
            <component :is="BEHAVIOR_ICONS[b]" class="size-4" :class="draft.paste.defaultBehavior === b ? 'text-accent' : 'text-muted'" />
            <span class="flex-1 text-[0.8125rem] font-medium">{{ t(`settings.paste.behaviors.${b}.title`) }}</span>
            <span
              class="flex size-3.5 items-center justify-center rounded-full border"
              :class="draft.paste.defaultBehavior === b ? 'border-accent' : 'border-line-strong'"
            >
              <span v-if="draft.paste.defaultBehavior === b" class="size-1.5 rounded-full bg-accent" />
            </span>
          </span>
          <span class="hint">{{ t(`settings.paste.behaviors.${b}.description`) }}</span>
        </button>
      </div>
      <div class="card divide-y divide-line">
        <SettingsRow :label="t('settings.paste.hideAfterAction')" :hint="t('settings.paste.hideAfterActionHint')">
          <Toggle v-model="draft.paste.hideAfterAction" :label="t('settings.paste.hideAfterAction')" />
        </SettingsRow>
      </div>
    </section>

    <SettingsCard :title="t('settings.paste.timingTitle')">
      <SettingsRow :label="t('settings.paste.restoreClipboard')" :hint="t('settings.paste.restoreClipboardHint')">
        <Toggle v-model="draft.paste.restoreClipboardAfterPaste" :label="t('settings.paste.restoreClipboard')" />
      </SettingsRow>
      <SettingsRow
        :label="t('settings.paste.restoreDelay')"
        :hint="t('settings.paste.restoreDelayHint')"
      >
        <NumberField
          v-model="draft.paste.restoreDelayMs"
          :min="0"
          :max="10000"
          :step="50"
          :suffix="t('settings.units.ms')"
          :disabled="!draft.paste.restoreClipboardAfterPaste"
        />
      </SettingsRow>
      <SettingsRow :label="t('settings.paste.simulateDelay')" :hint="t('settings.paste.simulateDelayHint')">
        <NumberField v-model="draft.paste.simulatePasteDelayMs" :min="0" :max="5000" :step="10" :suffix="t('settings.units.ms')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.paste.recordOutput')" :hint="t('settings.paste.recordOutputHint')">
        <Toggle v-model="draft.paste.recordCommandOutput" :label="t('settings.paste.recordOutput')" />
      </SettingsRow>
    </SettingsCard>

    <div v-if="needsAccessibility" class="flex items-center gap-3 rounded-lg bg-warning-soft px-4 py-3 text-warning">
      <ShieldAlert class="size-4 shrink-0" />
      <p class="flex-1 text-xs">{{ t('settings.paste.accessibilityWarning') }}</p>
      <button type="button" class="btn btn-xs btn-primary shrink-0" @click="settingsStore.requestAccessibility()">
        {{ t('settings.accessibility.request') }}
      </button>
    </div>
  </div>
</template>
