import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { clipboardApi, settingsApi, errorMessage, type AppSettings, type AppearanceSettings, type PlatformInfo } from '@/api'
import { deepClone } from '@/utils/format'
import { setHotkeyPlatform } from '@/utils/hotkey'
import { useUiStore } from './ui'

export const DEFAULT_APPEARANCE: AppearanceSettings = {
  theme: 'system',
  compactMode: false,
  showTrayIcon: true,
  showSourceApp: true,
  fontSize: 14,
  uiScale: 100,
  uiFont: '',
  monoFont: '',
  language: 'en',
}

/**
 * Persisted application settings (single source of truth for the whole UI).
 * Appearance is applied to the document by composables/useAppearance.ts, which watches
 * `effectiveAppearance` — so a settings form can live-preview with `previewAppearance(draft)`
 * and revert with `previewAppearance(null)`.
 */
export const useSettingsStore = defineStore('settings', () => {
  const settings = ref<AppSettings | null>(null)
  const platform = ref<PlatformInfo>({ os: guessOS(), accessibilityGranted: true })
  const loaded = ref(false)
  const saving = ref(false)
  const preview = ref<AppearanceSettings | null>(null)
  let a11yPollTimer: ReturnType<typeof setInterval> | null = null
  let a11yPollRemaining = 0

  function stopAccessibilityPoll() {
    if (a11yPollTimer !== null) {
      clearInterval(a11yPollTimer)
      a11yPollTimer = null
    }
    a11yPollRemaining = 0
  }

  function startAccessibilityPoll() {
    stopAccessibilityPoll()
    a11yPollRemaining = 15
    a11yPollTimer = setInterval(() => {
      if (a11yPollRemaining <= 0 || platform.value.os !== 'darwin' || platform.value.accessibilityGranted) {
        stopAccessibilityPoll()
        return
      }
      a11yPollRemaining -= 1
      void refreshPlatform()
    }, 2000)
  }

  const appearance = computed<AppearanceSettings>(() => ({ ...DEFAULT_APPEARANCE, ...(settings.value?.appearance ?? {}) }))
  const effectiveAppearance = computed<AppearanceSettings>(() => preview.value ?? appearance.value)

  async function load() {
    try {
      const [s, p] = await Promise.all([settingsApi.get(), settingsApi.platformInfo().catch(() => null)])
      settings.value = s
      if (p) {
        platform.value = p
        setHotkeyPlatform(p.os)
      }
    } catch (e) {
      console.error('[settings] load failed', e)
    } finally {
      loaded.value = true
    }
  }

  async function refreshPlatform() {
    try {
      platform.value = await settingsApi.platformInfo()
      if (platform.value.accessibilityGranted) stopAccessibilityPoll()
    } catch {
      /* ignore */
    }
  }

  async function requestAccessibility() {
    try {
      platform.value = await settingsApi.requestAccessibility()
      if (platform.value.os === 'darwin' && !platform.value.accessibilityGranted) {
        startAccessibilityPoll()
      } else {
        stopAccessibilityPoll()
      }
    } catch {
      /* ignore */
    }
  }

  async function openAccessibilitySettings() {
    try {
      await settingsApi.openAccessibilitySettings()
      if (platform.value.os === 'darwin' && !platform.value.accessibilityGranted) {
        startAccessibilityPoll()
      }
    } catch {
      /* ignore */
    }
  }

  /**
   * Persists a full settings object; returns the saved copy (or throws).
   * privacy.incognitoMode is always replaced by the live backend state: SaveSettings re-applies
   * it, and incognito is toggled outside the settings form (tray, hotkey, sidebar, timeout).
   */
  async function save(next: AppSettings): Promise<AppSettings> {
    saving.value = true
    try {
      try {
        next = { ...next, privacy: { ...next.privacy, incognitoMode: await clipboardApi.incognitoState() } }
      } catch {
        /* keep caller's value */
      }
      const saved = await settingsApi.save(next)
      settings.value = saved
      return saved
    } finally {
      saving.value = false
    }
  }

  /** Convenience: clone current settings, mutate, save. Shows an error toast on failure. */
  async function patch(mutate: (s: AppSettings) => void): Promise<boolean> {
    if (!settings.value) return false
    const next = deepClone(settings.value)
    mutate(next)
    try {
      await save(next)
      return true
    } catch (e) {
      useUiStore().error(errorMessage(e))
      return false
    }
  }

  function previewAppearance(a: AppearanceSettings | null) {
    preview.value = a ? deepClone(a) : null
  }

  /** Called on "incognito:changed" so the cached settings stay in sync. */
  function setIncognitoLocal(enabled: boolean) {
    if (settings.value) settings.value.privacy.incognitoMode = enabled
  }

  return {
    settings,
    platform,
    loaded,
    saving,
    appearance,
    effectiveAppearance,
    load,
    refreshPlatform,
    requestAccessibility,
    openAccessibilitySettings,
    save,
    patch,
    previewAppearance,
    setIncognitoLocal,
  }
})

function guessOS(): string {
  const ua = navigator.userAgent
  if (ua.includes('Mac')) return 'darwin'
  if (ua.includes('Win')) return 'windows'
  return 'linux'
}
