<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AppSettings } from '@/api'
import Toggle from '@/components/ui/Toggle.vue'
import SettingsCard from './SettingsCard.vue'
import SettingsRow from './SettingsRow.vue'
import NumberField from './NumberField.vue'

const props = defineProps<{ draft: AppSettings }>()
const { t } = useI18n()

const MIB = 1024 * 1024

/** maxItemSizeBytes edited in MiB (0 = no limit). */
const maxItemSizeMb = computed({
  get: () => Math.round((props.draft.retention.maxItemSizeBytes / MIB) * 10) / 10,
  set: (mb: number) => (props.draft.retention.maxItemSizeBytes = Math.round(mb * MIB)),
})

const formats = [
  { key: 'saveImages', label: 'settings.clipboard.saveImages', hint: 'settings.clipboard.saveImagesHint' },
  { key: 'saveFiles', label: 'settings.clipboard.saveFiles', hint: 'settings.clipboard.saveFilesHint' },
  { key: 'saveHtml', label: 'settings.clipboard.saveHtml', hint: 'settings.clipboard.saveHtmlHint' },
  { key: 'saveRtf', label: 'settings.clipboard.saveRtf', hint: 'settings.clipboard.saveRtfHint' },
] as const
</script>

<template>
  <div class="space-y-6">
    <SettingsCard :title="t('settings.clipboard.limitsTitle')" :description="t('settings.clipboard.limitsHint')">
      <SettingsRow :label="t('settings.clipboard.maxItems')" :hint="t('settings.clipboard.maxItemsHint')">
        <NumberField v-model="draft.retention.maxItems" :min="0" :max="100000" :step="100" :suffix="t('settings.units.items')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.clipboard.maxAgeDays')" :hint="t('settings.clipboard.maxAgeDaysHint')">
        <NumberField v-model="draft.retention.maxAgeDays" :min="0" :max="3650" :suffix="t('settings.units.days')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.clipboard.maxItemSize')" :hint="t('settings.clipboard.maxItemSizeHint')">
        <NumberField v-model="maxItemSizeMb" :min="0" :max="1024" :decimals="1" :suffix="t('settings.units.mb')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.clipboard.keepPinned')" :hint="t('settings.clipboard.keepPinnedHint')">
        <Toggle v-model="draft.retention.keepPinned" :label="t('settings.clipboard.keepPinned')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.clipboard.keepFavorites')" :hint="t('settings.clipboard.keepFavoritesHint')">
        <Toggle v-model="draft.retention.keepFavorites" :label="t('settings.clipboard.keepFavorites')" />
      </SettingsRow>
      <SettingsRow :label="t('settings.clipboard.deduplicate')" :hint="t('settings.clipboard.deduplicateHint')">
        <Toggle v-model="draft.retention.deduplicate" :label="t('settings.clipboard.deduplicate')" />
      </SettingsRow>
    </SettingsCard>

    <SettingsCard :title="t('settings.clipboard.formatsTitle')" :description="t('settings.clipboard.formatsHint')">
      <SettingsRow v-for="f in formats" :key="f.key" :label="t(f.label)" :hint="t(f.hint)">
        <Toggle v-model="draft.retention[f.key]" :label="t(f.label)" />
      </SettingsRow>
    </SettingsCard>
  </div>
</template>
