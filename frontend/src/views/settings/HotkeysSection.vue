<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { RotateCcw, TriangleAlert, SquareTerminal, ShieldAlert, ShieldCheck } from 'lucide-vue-next'
import type { AppSettings } from '@/api'
import { useAppStore } from '@/stores/app'
import { useSettingsStore } from '@/stores/settings'
import HotkeyInput from '@/components/ui/HotkeyInput.vue'
import HotkeyDisplay from '@/components/ui/HotkeyDisplay.vue'
import SettingsCard from './SettingsCard.vue'
import SettingsRow from './SettingsRow.vue'
import { APP_HOTKEY_IDS, DEFAULT_APP_HOTKEYS, type AppHotkeyId } from './sections'

const props = defineProps<{ draft: AppSettings }>()
const { t } = useI18n()
const app = useAppStore()
const settingsStore = useSettingsStore()

const isMacOS = computed(() => settingsStore.platform.os === 'darwin')

const MODIFIER_ALIASES: Record<string, string> = {
  ctrl: 'ctrl', control: 'ctrl', ctl: 'ctrl',
  alt: 'alt', option: 'alt', opt: 'alt',
  shift: 'shift',
  cmd: 'meta', command: 'meta', super: 'meta', meta: 'meta', win: 'meta', windows: 'meta',
}

/** Order-insensitive, alias-insensitive form of a hotkey string for duplicate detection. */
function normalizeHotkey(hk: string): string {
  const parts = hk.split('+').map((p) => p.trim().toLowerCase()).filter(Boolean)
  if (!parts.length) return ''
  const key = parts[parts.length - 1]
  const mods = parts.slice(0, -1).map((m) => MODIFIER_ALIASES[m] ?? m).sort()
  return [...mods, key].join('+')
}

/** For each hotkey id, the other ids bound to the same combination. */
const duplicates = computed(() => {
  const out: Partial<Record<AppHotkeyId, AppHotkeyId[]>> = {}
  for (const id of APP_HOTKEY_IDS) {
    const norm = normalizeHotkey(props.draft.hotkeys[id] ?? '')
    if (!norm) continue
    const others = APP_HOTKEY_IDS.filter((o) => o !== id && normalizeHotkey(props.draft.hotkeys[o] ?? '') === norm)
    if (others.length) out[id] = others
  }
  return out
})

function resetHotkey(id: AppHotkeyId) {
  props.draft.hotkeys[id] = DEFAULT_APP_HOTKEYS[id]
}
</script>

<template>
  <div class="space-y-6">
    <SettingsCard :title="t('settings.hotkeys.globalTitle')" :description="t('settings.hotkeys.globalHint')">
      <SettingsRow v-for="id in APP_HOTKEY_IDS" :key="id" :label="t(`settings.hotkeys.${id}`)" :hint="t(`settings.hotkeys.${id}Hint`)">
        <template v-if="duplicates[id]" #hint>
          <p class="mt-1.5 flex items-center gap-1 text-xs text-warning">
            <TriangleAlert class="size-3.5 shrink-0" />
            {{ t('settings.hotkeys.duplicate', { names: duplicates[id]!.map((o) => t(`settings.hotkeys.${o}`)).join(', ') }) }}
          </p>
        </template>
        <div class="w-52">
          <HotkeyInput v-model="draft.hotkeys[id]" />
        </div>
        <button
          type="button"
          class="btn btn-ghost btn-icon btn-sm"
          :class="draft.hotkeys[id] === DEFAULT_APP_HOTKEYS[id] ? 'invisible' : ''"
          :title="DEFAULT_APP_HOTKEYS[id] ? t('settings.hotkeys.resetTo', { hotkey: DEFAULT_APP_HOTKEYS[id] }) : t('settings.hotkeys.resetToNone')"
          @click="resetHotkey(id)"
        >
          <RotateCcw class="size-3.5" />
        </button>
      </SettingsRow>
    </SettingsCard>

    <div class="card flex items-start gap-3 px-4 py-3">
      <SquareTerminal class="mt-0.5 size-4 shrink-0 text-accent" />
      <div class="min-w-0 flex-1">
        <p class="text-[0.8125rem] font-medium">{{ t('settings.hotkeys.commandHotkeysTitle') }}</p>
        <p class="hint mt-0.5">{{ t('settings.hotkeys.commandHotkeysHint') }}</p>
      </div>
      <button type="button" class="btn btn-sm shrink-0" @click="app.navigate('commands')">
        {{ t('settings.hotkeys.openCommands') }}
      </button>
    </div>

    <div v-if="isMacOS" class="card flex items-start gap-3 px-4 py-3">
      <component
        :is="settingsStore.platform.accessibilityGranted ? ShieldCheck : ShieldAlert"
        class="mt-0.5 size-4 shrink-0"
        :class="settingsStore.platform.accessibilityGranted ? 'text-success' : 'text-warning'"
      />
      <div class="min-w-0 flex-1">
        <p class="text-[0.8125rem] font-medium">{{ t('settings.hotkeys.accessibilityTitle') }}</p>
        <p class="hint mt-0.5">
          {{ t('settings.hotkeys.accessibilityHint') }}
          <HotkeyDisplay v-if="draft.hotkeys.pasteAsPlainText" class="ml-1 align-middle" :hotkey="draft.hotkeys.pasteAsPlainText" />
        </p>
        <p class="mt-1 text-xs font-medium" :class="settingsStore.platform.accessibilityGranted ? 'text-success' : 'text-warning'">
          {{ settingsStore.platform.accessibilityGranted ? t('settings.accessibility.granted') : t('settings.accessibility.notGranted') }}
        </p>
      </div>
      <button
        v-if="!settingsStore.platform.accessibilityGranted"
        type="button"
        class="btn btn-sm btn-primary shrink-0"
        @click="settingsStore.requestAccessibility()"
      >
        {{ t('settings.accessibility.request') }}
      </button>
    </div>
  </div>
</template>
