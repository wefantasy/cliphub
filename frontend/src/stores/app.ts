import { defineStore } from 'pinia'
import { computed, ref, watch } from 'vue'
import { appApi, clipboardApi, errorMessage, updateApi, type CommandFormRequest, type TabId, type UpdateInfo } from '@/api'
import { i18n } from '@/i18n'
import { useSettingsStore } from './settings'
import { useUiStore } from './ui'

/** App shell state: navigation, incognito, global command-form requests. */
export const useAppStore = defineStore('app', () => {
  const activeTab = ref<TabId>('history')
  const incognito = ref(false)
  const version = ref('')
  const updateInfo = ref<UpdateInfo | null>(null)
  const checkingUpdate = ref(false)
  const updateError = ref('')
  const hasUpdate = computed(() => Boolean(updateInfo.value?.hasUpdate))
  /**
   * Pending "run command with form" request. Set by the "command:form_requested" backend
   * event (hotkey) or by the Commands view; consumed by views/commands/CommandFormDialog.vue
   * which is mounted globally in App.vue.
   */
  const formRequest = ref<CommandFormRequest | null>(null)

  /**
   * Re-reads the live incognito state. The backend auto-disables incognito after
   * Privacy.IncognitoTimeoutMinutes without emitting an event, so the cached flag can go stale.
   */
  async function syncIncognito() {
    try {
      setIncognito(await clipboardApi.incognitoState())
    } catch {
      /* backend unavailable */
    }
  }

  // Poll while incognito is on so the banner disappears when the timeout expires.
  let pollTimer: ReturnType<typeof setInterval> | undefined
  watch(incognito, (on) => {
    clearInterval(pollTimer)
    pollTimer = on ? setInterval(syncIncognito, 30_000) : undefined
  })

  async function init() {
    await syncIncognito()
    appApi.version().then((v) => (version.value = v)).catch(() => {})
    void syncUpdateStatus()
  }

  function applyUpdateInfo(info: UpdateInfo | null) {
    updateInfo.value = info
    if (info) updateError.value = ''
  }

  async function syncUpdateStatus() {
    try {
      const info = await updateApi.status()
      if (info) applyUpdateInfo(info)
    } catch {
      /* backend unavailable */
    }
  }

  async function checkForUpdates(): Promise<UpdateInfo | null> {
    if (checkingUpdate.value) return updateInfo.value
    checkingUpdate.value = true
    updateError.value = ''
    try {
      const info = await updateApi.check()
      applyUpdateInfo(info)
      return info
    } catch (e) {
      const msg = errorMessage(e)
      updateError.value = msg
      useUiStore().error(msg)
      return null
    } finally {
      checkingUpdate.value = false
    }
  }

  function navigate(tab: TabId) {
    activeTab.value = tab
  }

  function setIncognito(enabled: boolean) {
    incognito.value = enabled
    useSettingsStore().setIncognitoLocal(enabled)
  }

  /** Flips the state the user currently sees (syncing first so a stale flag can't invert the intent). */
  async function toggleIncognito() {
    const ui = useUiStore()
    const target = !incognito.value
    try {
      await syncIncognito()
      if (incognito.value === target) return
      const enabled = await clipboardApi.toggleIncognito()
      setIncognito(enabled)
      ui.info(i18n.global.t(enabled ? 'common.incognito.enabledToast' : 'common.incognito.disabledToast'))
    } catch (e) {
      ui.error(errorMessage(e))
    }
  }

  function requestForm(req: CommandFormRequest | null) {
    formRequest.value = req
  }

  return {
    activeTab,
    incognito,
    version,
    updateInfo,
    checkingUpdate,
    updateError,
    hasUpdate,
    formRequest,
    init,
    navigate,
    setIncognito,
    syncIncognito,
    toggleIncognito,
    requestForm,
    applyUpdateInfo,
    syncUpdateStatus,
    checkForUpdates,
  }
})
