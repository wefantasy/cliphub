<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Browser } from '@wailsio/runtime'
import { CircleAlert, CircleCheck, Download, ExternalLink, FolderOpen, RefreshCw, ShieldAlert, ShieldCheck } from 'lucide-vue-next'
import { errorMessage } from '@/api'
import { useAppStore } from '@/stores/app'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import { formatDate, formatDateTime } from '@/utils/format'
import HotkeyDisplay from '@/components/ui/HotkeyDisplay.vue'
import { APP_HOTKEY_IDS } from './sections'
import logo128 from '@/assets/logo-128.png'

const { t } = useI18n()
const app = useAppStore()
const settingsStore = useSettingsStore()
const ui = useUiStore()

const RELEASES_FALLBACK_URL = 'https://github.com/wefantasy/cliphub/releases'

const OS_LABELS: Record<string, string> = { darwin: 'macOS', windows: 'Windows', linux: 'Linux' }
const os = computed(() => settingsStore.platform.os)
const osLabel = computed(() => OS_LABELS[os.value] ?? os.value)

/** service.DefaultDataDir() = os.UserConfigDir()/ClipHub (no API exposes the resolved path). */
const DATA_DIRS: { os: string; label: string; paths: string[] }[] = [
  { os: 'darwin', label: 'macOS', paths: ['~/Library/Application Support/ClipHub'] },
  { os: 'windows', label: 'Windows', paths: ['%AppData%\\ClipHub'] },
  { os: 'linux', label: 'Linux', paths: ['$XDG_CONFIG_HOME/ClipHub', '~/.config/ClipHub'] },
]

const refreshing = ref(false)
async function recheckAccessibility() {
  refreshing.value = true
  try {
    await settingsStore.refreshPlatform()
  } finally {
    refreshing.value = false
  }
}

const updateIcon = computed(() => {
  if (app.checkingUpdate) return RefreshCw
  if (app.hasUpdate) return Download
  if (app.updateError && !app.updateInfo) return CircleAlert
  if (app.updateInfo) return CircleCheck
  return RefreshCw
})

const updateIconClass = computed(() => {
  if (app.checkingUpdate) return 'animate-spin text-muted'
  if (app.hasUpdate) return 'text-success'
  if (app.updateError && !app.updateInfo) return 'text-danger'
  if (app.updateInfo) return 'text-success'
  return 'text-muted'
})

async function openReleaseDownload() {
  const target = app.updateInfo?.releaseUrl || RELEASES_FALLBACK_URL
  try {
    await Browser.OpenURL(target)
  } catch (e) {
    ui.error(errorMessage(e))
  }
}
const accessibilityDescriptionKey = computed(() => {
  if (os.value === 'darwin') return 'settings.accessibility.descriptionMac'
  if (os.value === 'linux') return 'settings.accessibility.descriptionLinux'
  return 'settings.accessibility.descriptionWindows'
})

const globalHotkeys = computed(() =>
  APP_HOTKEY_IDS.map((id) => ({ id, hotkey: settingsStore.settings?.hotkeys[id] ?? '' })),
)

const inAppShortcuts = computed(() => {
  const mod = os.value === 'darwin' ? 'Cmd' : 'Ctrl'
  return [
    { key: 'tabs', hotkeys: [`${mod}+1`, `${mod}+2`, `${mod}+3`] },
    { key: 'openSettings', hotkeys: [`${mod}+,`] },
    { key: 'saveSettings', hotkeys: [`${mod}+S`] },
    { key: 'hideWindow', hotkeys: ['Escape'] },
    { key: 'historyNavigate', hotkeys: ['Up', 'Down'] },
    { key: 'historyPaste', hotkeys: ['Enter'] },
    { key: 'historyPastePlain', hotkeys: ['Shift+Enter'] },
    { key: 'historyPin', hotkeys: [`${mod}+P`] },
    { key: 'historyFavorite', hotkeys: [`${mod}+D`] },
  ]
})
</script>

<template>
  <div class="space-y-6">
    <div class="card divide-y divide-line">
      <div class="flex items-center gap-4 px-5 py-4">
        <img
          :src="logo128"
          :alt="t('common.appName')"
          class="size-12 shrink-0 select-none object-contain"
          draggable="false"
        />
        <div class="min-w-0 flex-1">
          <div class="flex items-baseline gap-2">
            <h2 class="text-base font-semibold">{{ t('common.appName') }}</h2>
            <span class="selectable text-xs tabular-nums text-muted">{{ app.version ? `v${app.version}` : t('common.state.unknown') }}</span>
          </div>
          <p class="hint mt-0.5">{{ t('common.tagline') }}</p>
        </div>
        <span class="badge">{{ osLabel }}</span>
      </div>

      <div class="flex items-start gap-3 px-5 py-3.5">
        <component :is="updateIcon" class="mt-0.5 size-4 shrink-0" :class="updateIconClass" />
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[0.8125rem] font-medium">{{ t('settings.about.update.title') }}</span>
            <span v-if="app.hasUpdate && app.updateInfo" class="badge badge-success">
              {{ t('settings.about.update.availableBadge', { version: `v${app.updateInfo.latestVersion}` }) }}
            </span>
            <span v-else-if="app.updateError && !app.checkingUpdate" class="badge badge-danger">
              {{ t('settings.about.update.errorBadge') }}
            </span>
            <span v-else-if="app.updateInfo && !app.checkingUpdate" class="badge badge-success">
              {{ t('settings.about.update.upToDateBadge') }}
            </span>
          </div>

          <p v-if="app.checkingUpdate" class="hint mt-0.5">
            {{ t('settings.about.update.checking') }}
          </p>
          <template v-else-if="app.hasUpdate && app.updateInfo">
            <p class="hint mt-0.5">
              {{ t('settings.about.update.availableHint', { latest: `v${app.updateInfo.latestVersion}` }) }}
              <span v-if="app.updateInfo.publishedAt">
                · {{ t('settings.about.update.publishedAt', { date: formatDate(app.updateInfo.publishedAt) }) }}
              </span>
            </p>
            <details v-if="app.updateInfo.releaseNotes?.trim()" class="mt-2">
              <summary class="cursor-pointer select-none text-xs font-medium text-muted hover:text-fg">
                {{ t('settings.about.update.releaseNotes') }}
              </summary>
              <pre class="selectable mt-1.5 max-h-48 overflow-y-auto whitespace-pre-wrap rounded-md border border-line bg-app/60 p-2.5 font-mono text-xs text-muted">{{ app.updateInfo.releaseNotes }}</pre>
            </details>
          </template>
          <p v-else-if="app.updateInfo" class="hint mt-0.5">
            {{ t('settings.about.update.upToDateHint', { version: app.version ? `v${app.version}` : t('common.state.unknown') }) }}
            <span v-if="app.updateInfo.checkedAt">
              · {{ t('settings.about.update.lastChecked', { time: formatDateTime(app.updateInfo.checkedAt) }) }}
            </span>
          </p>
          <p v-else-if="app.updateError" class="hint mt-0.5">
            {{ t('settings.about.update.errorHint') }}
          </p>
          <p v-else class="hint mt-0.5">
            {{ t('settings.about.update.idleHint') }}
          </p>

          <p v-if="app.updateError && !app.checkingUpdate" class="selectable mt-1 text-xs text-danger">
            {{ app.updateError }}
          </p>
        </div>

        <div class="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
          <button
            v-if="app.hasUpdate"
            type="button"
            class="btn btn-sm btn-primary"
            @click="openReleaseDownload"
          >
            <ExternalLink class="size-3.5" />
            {{ t('settings.about.update.download') }}
          </button>
          <button type="button" class="btn btn-sm" :disabled="app.checkingUpdate" @click="app.checkForUpdates()">
            <RefreshCw class="size-3.5" :class="app.checkingUpdate ? 'animate-spin' : ''" />
            {{ app.checkingUpdate ? t('settings.about.update.checkingShort') : t('settings.about.update.checkButton') }}
          </button>
        </div>
      </div>
    </div>

    <section class="space-y-2">
      <h3 class="panel-title px-1">{{ t('settings.about.systemTitle') }}</h3>
      <div class="card divide-y divide-line">
        <div class="flex items-start gap-3 px-4 py-3">
          <component
            :is="settingsStore.platform.accessibilityGranted ? ShieldCheck : ShieldAlert"
            class="mt-0.5 size-4 shrink-0"
            :class="settingsStore.platform.accessibilityGranted ? 'text-success' : 'text-warning'"
          />
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="text-[0.8125rem] font-medium">{{ t('settings.accessibility.title') }}</span>
              <span class="badge" :class="settingsStore.platform.accessibilityGranted ? 'badge-success' : 'badge-warning'">
                {{ settingsStore.platform.accessibilityGranted ? t('settings.accessibility.granted') : t('settings.accessibility.notGranted') }}
              </span>
            </div>
            <p class="hint mt-0.5">{{ t(accessibilityDescriptionKey) }}</p>
            <ol v-if="os === 'darwin' && !settingsStore.platform.accessibilityGranted" class="mt-2 list-decimal space-y-0.5 pl-4 text-xs text-muted">
              <li>{{ t('settings.accessibility.step1') }}</li>
              <li>{{ t('settings.accessibility.step2') }}</li>
              <li>{{ t('settings.accessibility.step3') }}</li>
            </ol>
            <p v-if="os === 'darwin' && !settingsStore.platform.accessibilityGranted" class="mt-2 text-xs text-warning">
              {{ t('settings.accessibility.upgradeTip') }}
            </p>
          </div>
          <div class="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
            <button
              v-if="os === 'darwin' && !settingsStore.platform.accessibilityGranted"
              type="button"
              class="btn btn-sm btn-primary"
              @click="settingsStore.requestAccessibility()"
            >
              {{ t('settings.accessibility.request') }}
            </button>
            <button
              v-if="os === 'darwin' && !settingsStore.platform.accessibilityGranted"
              type="button"
              class="btn btn-sm"
              @click="settingsStore.openAccessibilitySettings()"
            >
              <ExternalLink class="size-3.5" />
              {{ t('settings.accessibility.openSettings') }}
            </button>
            <button type="button" class="btn btn-sm" :disabled="refreshing" @click="recheckAccessibility">
              <RefreshCw class="size-3.5" :class="refreshing ? 'animate-spin' : ''" />
              {{ t('settings.accessibility.recheck') }}
            </button>
          </div>
        </div>
        <div class="flex items-start gap-3 px-4 py-3">
          <FolderOpen class="mt-0.5 size-4 shrink-0 text-muted" />
          <div class="min-w-0 flex-1">
            <div class="text-[0.8125rem] font-medium">{{ t('settings.about.dataDir') }}</div>
            <p class="hint mt-0.5">{{ t('settings.about.dataDirHint') }}</p>
            <ul class="mt-2 space-y-1">
              <li v-for="d in DATA_DIRS" :key="d.os" class="flex items-baseline gap-2 text-xs">
                <span class="w-16 shrink-0" :class="d.os === os ? 'font-medium text-fg' : 'text-subtle'">{{ d.label }}</span>
                <span class="flex min-w-0 flex-wrap gap-x-2">
                  <code v-for="p in d.paths" :key="p" class="selectable font-mono" :class="d.os === os ? 'text-fg' : 'text-subtle'">{{ p }}</code>
                </span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </section>

    <section class="space-y-2">
      <h3 class="panel-title px-1">{{ t('common.shortcuts.title') }}</h3>
      <div class="grid gap-4 lg:grid-cols-2">
        <div class="card px-4 py-3">
          <h4 class="mb-2 text-xs font-medium text-muted">{{ t('settings.about.globalShortcuts') }}</h4>
          <ul class="space-y-1.5">
            <li v-for="h in globalHotkeys" :key="h.id" class="flex items-center justify-between gap-3 text-[0.8125rem]">
              <span class="truncate">{{ t(`settings.hotkeys.${h.id}`) }}</span>
              <HotkeyDisplay v-if="h.hotkey" :hotkey="h.hotkey" />
              <span v-else class="text-xs text-subtle">{{ t('common.state.none') }}</span>
            </li>
          </ul>
        </div>
        <div class="card px-4 py-3">
          <h4 class="mb-2 text-xs font-medium text-muted">{{ t('settings.about.inAppShortcuts') }}</h4>
          <ul class="space-y-1.5">
            <li v-for="s in inAppShortcuts" :key="s.key" class="flex items-center justify-between gap-3 text-[0.8125rem]">
              <span class="truncate">{{ t(`settings.about.shortcuts.${s.key}`) }}</span>
              <span class="flex shrink-0 items-center gap-1.5">
                <HotkeyDisplay v-for="hk in s.hotkeys" :key="hk" :hotkey="hk" />
              </span>
            </li>
          </ul>
        </div>
      </div>
    </section>
  </div>
</template>
