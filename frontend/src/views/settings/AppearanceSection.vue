<script setup lang="ts">
import { computed, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { Monitor, Sun, Moon } from 'lucide-vue-next'
import type { AppSettings, ThemeMode } from '@/api'
import Toggle from '@/components/ui/Toggle.vue'
import Segmented from '@/components/ui/Segmented.vue'
import SettingsCard from './SettingsCard.vue'
import SettingsRow from './SettingsRow.vue'
import NumberField from './NumberField.vue'
import FontSelect from './FontSelect.vue'
import AppearancePreview from './AppearancePreview.vue'

const props = defineProps<{ draft: AppSettings }>()
const { t } = useI18n()

const UI_FONT_PRESETS = ['Inter', 'SF Pro Text', 'Segoe UI', 'PingFang SC', 'Microsoft YaHei UI', 'Noto Sans SC']
const CODE_FONT_PRESETS = ['JetBrains Mono', 'SF Mono', 'Cascadia Code', 'Consolas', 'Menlo', 'Fira Code']
const UI_SCALE_MIN = 100
const UI_SCALE_MAX = 150

const themeOptions = computed<{ value: ThemeMode; label: string; icon: Component }[]>(() => [
  { value: 'system', label: t('common.theme.system'), icon: Monitor },
  { value: 'light', label: t('common.theme.light'), icon: Sun },
  { value: 'dark', label: t('common.theme.dark'), icon: Moon },
])

const uiScale = computed({
  get: () => Math.min(UI_SCALE_MAX, Math.max(UI_SCALE_MIN, Number(props.draft.appearance.uiScale) || 100)),
  set: (v: number) => (props.draft.appearance.uiScale = Math.min(UI_SCALE_MAX, Math.max(UI_SCALE_MIN, Math.round(v / 10) * 10))),
})
</script>

<template>
  <div class="space-y-6">
    <AppearancePreview :appearance="draft.appearance" />

    <SettingsCard :title="t('settings.appearance.themeTitle')">
      <SettingsRow :label="t('common.theme.label')" :hint="t('settings.appearance.themeHint')">
        <Segmented v-model="draft.appearance.theme" :options="themeOptions" />
      </SettingsRow>
      <SettingsRow :label="t('settings.appearance.uiScale')" :hint="t('settings.appearance.uiScaleHint')">
        <input
          v-model.number="uiScale"
          type="range"
          class="w-36 accent-accent"
          :min="UI_SCALE_MIN"
          :max="UI_SCALE_MAX"
          step="10"
          :aria-label="t('settings.appearance.uiScale')"
        />
        <span class="w-11 text-right text-[0.8125rem] tabular-nums text-muted">{{ uiScale }}%</span>
      </SettingsRow>
      <SettingsRow :label="t('settings.appearance.compactMode')" :hint="t('settings.appearance.compactModeHint')">
        <Toggle v-model="draft.appearance.compactMode" :label="t('settings.appearance.compactMode')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.appearance.showSourceApp')" :hint="t('settings.appearance.showSourceAppHint')">
        <Toggle v-model="draft.appearance.showSourceApp" :label="t('settings.appearance.showSourceApp')" />
      </SettingsRow>
    </SettingsCard>

    <SettingsCard :title="t('settings.appearance.fontsTitle')">
      <SettingsRow :label="t('settings.appearance.fontSize')" :hint="t('settings.appearance.fontSizeHint')">
        <NumberField v-model="draft.appearance.fontSize" :min="10" :max="24" :suffix="t('settings.units.px')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.appearance.uiFont')" :hint="t('settings.appearance.uiFontHint')">
        <FontSelect v-model="draft.appearance.uiFont" :presets="UI_FONT_PRESETS" :placeholder="t('settings.appearance.fontCustomPlaceholder')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.appearance.monoFont')" :hint="t('settings.appearance.monoFontHint')">
        <FontSelect v-model="draft.appearance.monoFont" :presets="CODE_FONT_PRESETS" :placeholder="t('settings.appearance.fontCustomPlaceholder')" />
      </SettingsRow>
    </SettingsCard>
  </div>
</template>
