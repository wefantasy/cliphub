<script setup lang="ts">
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleAlert } from 'lucide-vue-next'
import { errorMessage, type AppSettings } from '@/api'
import { useAppStore } from '@/stores/app'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import { deepClone } from '@/utils/format'
import { isModPressed } from '@/utils/hotkey'
import Spinner from '@/components/ui/Spinner.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import HotkeyDisplay from '@/components/ui/HotkeyDisplay.vue'
import { SETTINGS_SECTIONS, selectedSettingsSection } from './sections'
import GeneralSection from './GeneralSection.vue'
import AppearanceSection from './AppearanceSection.vue'
import HotkeysSection from './HotkeysSection.vue'
import ClipboardSection from './ClipboardSection.vue'
import PrivacySection from './PrivacySection.vue'
import PasteSection from './PasteSection.vue'
import StorageSection from './StorageSection.vue'
import AboutSection from './AboutSection.vue'

const { t } = useI18n()
const app = useAppStore()
const settingsStore = useSettingsStore()
const ui = useUiStore()

const active = ref(false)
const scroller = ref<HTMLElement | null>(null)
const saveHotkey = computed(() => (settingsStore.platform.os === 'darwin' ? 'Cmd+S' : 'Ctrl+S'))

// ----- draft model -----
const draft = ref<AppSettings | null>(null)

/**
 * Comparable form of settings: ignores updatedAt and the live incognito flag (toggled outside the
 * draft) and treats null lists like empty ones.
 */
function comparable(s: AppSettings): string {
  const c = deepClone(s)
  c.updatedAt = ''
  c.privacy.incognitoMode = false
  c.privacy.ignoredApps = c.privacy.ignoredApps ?? []
  c.privacy.sensitivePatterns = c.privacy.sensitivePatterns ?? []
  c.hotkeys.quickPasteSlots = c.hotkeys.quickPasteSlots ?? []
  return JSON.stringify(c)
}

const dirty = computed(() => !!draft.value && !!settingsStore.settings && comparable(draft.value) !== comparable(settingsStore.settings))
const appearanceDirty = computed(
  () =>
    !!draft.value &&
    !!settingsStore.settings &&
    JSON.stringify(draft.value.appearance) !== JSON.stringify(settingsStore.settings.appearance),
)

function resetDraft() {
  draft.value = settingsStore.settings ? deepClone(settingsStore.settings) : null
}

// External settings changes (sidebar theme / language switches, first load).
watch(
  () => settingsStore.settings,
  (next, prev) => {
    if (!next) return
    if (!draft.value || !prev || comparable(draft.value) === comparable(prev)) {
      resetDraft()
      return
    }
    // Dirty: only adopt the externally changed fields the user hasn't touched.
    if (draft.value.appearance.theme === prev.appearance.theme) draft.value.appearance.theme = next.appearance.theme
    if (draft.value.appearance.language === prev.appearance.language) draft.value.appearance.language = next.appearance.language
  },
  { immediate: true },
)

// ----- live appearance preview -----
function applyPreview() {
  if (active.value && draft.value && appearanceDirty.value) settingsStore.previewAppearance(draft.value.appearance)
  else settingsStore.previewAppearance(null)
}
watch(() => draft.value?.appearance, applyPreview, { deep: true })
watch(appearanceDirty, applyPreview)

// ----- save / discard -----
function clampNumber(v: unknown, min: number, max: number, fallback: number): number {
  const n = Math.round(Number(v))
  return Number.isFinite(n) ? Math.min(max, Math.max(min, n)) : fallback
}

/** Final guard against out-of-range values (the backend persists settings without validation). */
function normalized(s: AppSettings): AppSettings {
  const next = deepClone(s)
  const r = next.retention
  r.maxItems = clampNumber(r.maxItems, 0, 100000, 1000)
  r.maxAgeDays = clampNumber(r.maxAgeDays, 0, 3650, 30)
  r.maxItemSizeBytes = clampNumber(r.maxItemSizeBytes, 0, 1024 * 1024 * 1024, 10 * 1024 * 1024)
  next.privacy.incognitoTimeoutMinutes = clampNumber(next.privacy.incognitoTimeoutMinutes, 0, 1440, 30)
  next.privacy.ignoredApps = (next.privacy.ignoredApps ?? []).map((a) => a.trim()).filter(Boolean)
  next.privacy.sensitivePatterns = (next.privacy.sensitivePatterns ?? []).filter((p) => p.trim() !== '')
  const a = next.appearance
  a.fontSize = clampNumber(a.fontSize, 10, 24, 14)
  a.uiScale = clampNumber(a.uiScale, 100, 150, 100)
  a.uiFont = (a.uiFont ?? '').trim()
  a.monoFont = (a.monoFont ?? '').trim()
  const p = next.paste
  p.restoreDelayMs = clampNumber(p.restoreDelayMs, 0, 10000, 300)
  p.simulatePasteDelayMs = clampNumber(p.simulatePasteDelayMs, 0, 5000, 50)
  // Incognito is toggled live elsewhere and SaveSettings applies the saved value: never write a stale one.
  next.privacy.incognitoMode = app.incognito
  return next
}

async function save() {
  if (settingsStore.saving) return
  // Commit pending edits in focused inputs (NumberField clamps on blur, TagInput adds on blur).
  ;(document.activeElement as HTMLElement | null)?.blur?.()
  await nextTick()
  if (!draft.value || !dirty.value) return
  try {
    const saved = await settingsStore.save(normalized(draft.value))
    draft.value = deepClone(saved)
    settingsStore.previewAppearance(null)
    ui.success(t('settings.saved'))
  } catch (e) {
    ui.error(errorMessage(e))
  }
}

function discard() {
  resetDraft()
  settingsStore.previewAppearance(null)
}

// ----- navigation -----
const currentSection = computed(() => SETTINGS_SECTIONS.find((s) => s.id === selectedSettingsSection.value) ?? SETTINGS_SECTIONS[0])
watch(selectedSettingsSection, () => scroller.value?.scrollTo({ top: 0 }))

// ----- lifecycle / keyboard -----
function onKeydown(e: KeyboardEvent) {
  if (ui.modalDepth > 0) return
  if (isModPressed(e) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 's') {
    e.preventDefault()
    save()
  }
}

onActivated(() => {
  active.value = true
  document.addEventListener('keydown', onKeydown)
  applyPreview()
})
onDeactivated(() => {
  active.value = false
  document.removeEventListener('keydown', onKeydown)
  settingsStore.previewAppearance(null)
})
onBeforeUnmount(() => {
  active.value = false
  document.removeEventListener('keydown', onKeydown)
  settingsStore.previewAppearance(null)
})
</script>

<template>
  <div class="flex overflow-hidden">
    <!-- Section nav -->
    <nav class="flex w-44 shrink-0 flex-col gap-0.5 overflow-y-auto border-r border-line bg-surface/40 p-2 max-md:w-auto">
      <h1 class="px-2.5 pb-2 pt-1.5 text-sm font-semibold max-md:hidden">{{ t('common.nav.settings') }}</h1>
      <button
        v-for="s in SETTINGS_SECTIONS"
        :key="s.id"
        type="button"
        class="relative flex items-center gap-2.5 rounded-md px-2.5 py-1.5 text-left text-[0.8125rem] transition-colors"
        :class="selectedSettingsSection === s.id ? 'bg-accent-soft font-medium text-accent' : 'text-muted hover:bg-hover hover:text-fg'"
        :aria-current="selectedSettingsSection === s.id ? 'page' : undefined"
        :title="t(`settings.sections.${s.id}.title`)"
        @click="selectedSettingsSection = s.id"
      >
        <component :is="s.icon" class="size-4 shrink-0" />
        <span class="truncate max-md:hidden">{{ t(`settings.sections.${s.id}.title`) }}</span>
        <span
          v-if="s.id === 'about' && app.hasUpdate"
          class="ml-auto size-1.5 shrink-0 rounded-full bg-danger ring-2 ring-danger/20 max-md:absolute max-md:right-1 max-md:top-1 max-md:ml-0"
          aria-hidden="true"
        />
      </button>
    </nav>

    <!-- Content -->
    <div class="relative flex min-w-0 flex-1 flex-col">
      <div ref="scroller" class="min-h-0 flex-1 overflow-y-auto">
        <div v-if="!settingsStore.settings || !draft" class="flex h-full items-center justify-center">
          <div v-if="!settingsStore.loaded" class="flex items-center gap-2 text-muted">
            <Spinner />
            <span>{{ t('common.state.loading') }}</span>
          </div>
          <EmptyState v-else :icon="CircleAlert" :title="t('common.errors.backendUnavailable')">
            <button type="button" class="btn btn-sm" @click="settingsStore.load()">{{ t('common.actions.retry') }}</button>
          </EmptyState>
        </div>

        <div v-else class="mx-auto max-w-3xl px-6 pb-24 pt-5">
          <header class="mb-5 flex items-start gap-3">
            <div class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent">
              <component :is="currentSection.icon" class="size-[1.125rem]" />
            </div>
            <div class="min-w-0">
              <h2 class="text-base font-semibold">{{ t(`settings.sections.${currentSection.id}.title`) }}</h2>
              <p class="hint mt-0.5">{{ t(`settings.sections.${currentSection.id}.description`) }}</p>
            </div>
          </header>

          <GeneralSection v-if="currentSection.id === 'general'" :draft="draft" />
          <AppearanceSection v-else-if="currentSection.id === 'appearance'" :draft="draft" />
          <HotkeysSection v-else-if="currentSection.id === 'hotkeys'" :draft="draft" />
          <ClipboardSection v-else-if="currentSection.id === 'clipboard'" :draft="draft" />
          <PrivacySection v-else-if="currentSection.id === 'privacy'" :draft="draft" />
          <PasteSection v-else-if="currentSection.id === 'paste'" :draft="draft" />
          <StorageSection v-else-if="currentSection.id === 'storage'" :active="active" />
          <AboutSection v-else />
        </div>
      </div>

      <!-- Unsaved changes bar -->
      <Transition
        enter-active-class="transition duration-150 ease-out"
        enter-from-class="translate-y-2 opacity-0"
        leave-active-class="transition duration-100 ease-in"
        leave-to-class="translate-y-2 opacity-0"
      >
        <div v-if="dirty" class="pointer-events-none absolute inset-x-0 bottom-0 flex justify-center px-6 pb-4">
          <div
            class="pointer-events-auto flex w-full max-w-3xl items-center gap-3 rounded-lg border border-line bg-elevated px-4 py-2.5 shadow-[var(--shadow-pop)]"
          >
            <span class="size-2 shrink-0 rounded-full bg-warning" />
            <span class="min-w-0 flex-1 truncate text-[0.8125rem] font-medium">{{ t('settings.unsaved') }}</span>
            <HotkeyDisplay class="shrink-0" :title="t('settings.saveShortcut')" :hotkey="saveHotkey" />
            <button type="button" class="btn btn-sm" :disabled="settingsStore.saving" @click="discard">
              {{ t('common.actions.discard') }}
            </button>
            <button type="button" class="btn btn-primary btn-sm" :disabled="settingsStore.saving" @click="save">
              {{ settingsStore.saving ? t('common.state.saving') : t('common.actions.save') }}
            </button>
          </div>
        </div>
      </Transition>
    </div>
  </div>
</template>
