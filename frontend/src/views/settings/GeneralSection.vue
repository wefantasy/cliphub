<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { TriangleAlert } from 'lucide-vue-next'
import type { AppSettings } from '@/api'
import { LOCALES, normalizeLocale } from '@/i18n'
import { useSettingsStore } from '@/stores/settings'
import Toggle from '@/components/ui/Toggle.vue'
import Select from '@/components/ui/Select.vue'
import HotkeyDisplay from '@/components/ui/HotkeyDisplay.vue'
import SettingsCard from './SettingsCard.vue'
import SettingsRow from './SettingsRow.vue'

const props = defineProps<{ draft: AppSettings }>()
const { t } = useI18n()
const settingsStore = useSettingsStore()

const isMacOS = computed(() => settingsStore.platform.os === 'darwin')
const localeOptions = LOCALES.map((l) => ({ value: l.code, label: l.label }))
const language = computed({
  get: () => normalizeLocale(props.draft.appearance.language),
  set: (v: string) => (props.draft.appearance.language = v),
})
</script>

<template>
  <div class="space-y-6">
    <SettingsCard :title="t('settings.general.languageTitle')">
      <SettingsRow :label="t('common.language.label')" :hint="t('settings.general.languageHint')">
        <Select v-model="language" :options="localeOptions" class="w-44" />
      </SettingsRow>
    </SettingsCard>

    <SettingsCard :title="t('settings.general.startupTitle')">
      <SettingsRow :label="t('settings.general.launchAtLogin')" :hint="t('settings.general.launchAtLoginHint')">
        <Toggle v-model="draft.startup.launchAtLogin" :label="t('settings.general.launchAtLogin')" />
      </SettingsRow>
      <SettingsRow
        :label="t('settings.general.startMinimized')"
        :hint="t(isMacOS ? 'settings.general.startMinimizedHintMac' : 'settings.general.startMinimizedHint')"
      >
        <Toggle v-model="draft.startup.startMinimized" :label="t('settings.general.startMinimized')" />
      </SettingsRow>
      <SettingsRow
        :label="t(isMacOS ? 'settings.general.showTrayIconMac' : 'settings.general.showTrayIcon')"
        :hint="t('settings.general.showTrayIconHint')"
      >
        <template #hint>
          <p v-if="!draft.appearance.showTrayIcon" class="mt-1.5 flex flex-wrap items-center gap-1 text-xs text-warning">
            <TriangleAlert class="size-3.5 shrink-0" />
            <span>{{ t('settings.general.trayHiddenWarning') }}</span>
            <HotkeyDisplay v-if="draft.hotkeys.toggleWindow" :hotkey="draft.hotkeys.toggleWindow" />
            <span v-else>{{ t('settings.general.trayHiddenNoHotkey') }}</span>
          </p>
        </template>
        <Toggle v-model="draft.appearance.showTrayIcon" :label="t('settings.general.showTrayIcon')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.general.checkUpdates')" :hint="t('settings.general.checkUpdatesHint')">
        <Toggle v-model="draft.startup.checkUpdates" :label="t('settings.general.checkUpdates')" />
      </SettingsRow>
    </SettingsCard>
  </div>
</template>
