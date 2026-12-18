<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { ClipboardList, SquareTerminal, Settings, EyeOff, Eye, Sun, Moon, Monitor, Languages, ShieldAlert, X } from 'lucide-vue-next'
import { onBackendEvent, windowApi, type TabId, type ThemeMode } from '@/api'
import { useAppStore } from '@/stores/app'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import { useAppearance } from '@/composables/useAppearance'
import { LOCALES, normalizeLocale } from '@/i18n'
import { isModPressed, modKey } from '@/utils/hotkey'
import Toasts from '@/components/ui/Toasts.vue'
import ConfirmDialog from '@/components/ui/ConfirmDialog.vue'
import HistoryView from '@/views/history/HistoryView.vue'
import CommandsView from '@/views/commands/CommandsView.vue'
import SettingsView from '@/views/settings/SettingsView.vue'
import CommandFormDialog from '@/views/commands/CommandFormDialog.vue'
import { selectedSettingsSection } from '@/views/settings/sections'
import logo64 from '@/assets/logo-64.png'

const { t, locale } = useI18n()
const app = useAppStore()
const settings = useSettingsStore()
const ui = useUiStore()

useAppearance()

const navItems: { id: TabId; icon: Component; key: string }[] = [
  { id: 'history', icon: ClipboardList, key: '1' },
  { id: 'commands', icon: SquareTerminal, key: '2' },
  { id: 'settings', icon: Settings, key: '3' },
]
const views: Record<TabId, Component> = { history: HistoryView, commands: CommandsView, settings: SettingsView }

// ----- theme / language quick switches (persisted through settings) -----
const themeOrder: ThemeMode[] = ['system', 'light', 'dark']
const themeIcon = computed(() => ({ system: Monitor, light: Sun, dark: Moon })[settings.appearance.theme] ?? Monitor)
function cycleTheme() {
  const cur = settings.appearance.theme
  const next = themeOrder[(themeOrder.indexOf(cur) + 1) % themeOrder.length]
  settings.patch((s) => (s.appearance.theme = next))
}
function cycleLanguage() {
  const cur = normalizeLocale(settings.appearance.language)
  const idx = LOCALES.findIndex((l) => l.code === cur)
  const next = LOCALES[(idx + 1) % LOCALES.length].code
  settings.patch((s) => (s.appearance.language = next))
}
const currentLocaleLabel = computed(() => LOCALES.find((l) => l.code === locale.value)?.label ?? locale.value)

// ----- accessibility banner (macOS paste simulation needs it) -----
const a11yDismissed = ref(false)
const showA11yBanner = computed(
  () => settings.loaded && settings.platform.os === 'darwin' && !settings.platform.accessibilityGranted && !a11yDismissed.value,
)

function openAboutSettings() {
  selectedSettingsSection.value = 'about'
  app.navigate('settings')
}

// ----- backend events -----
onBackendEvent('navigate:tab', (tab) => {
  // Keep an open dialog (e.g. unsaved command editor) on its own tab.
  if (ui.modalDepth > 0) return
  if (tab === 'history' || tab === 'commands' || tab === 'settings') app.navigate(tab)
})
onBackendEvent('incognito:changed', (enabled) => app.setIncognito(!!enabled))
onBackendEvent('command:form_requested', (req) => app.requestForm(req))
onBackendEvent('command:notify', (p) => ui.info(p?.message ?? '', p?.title || undefined))
onBackendEvent('update:checked', (info) => {
  if (info) app.applyUpdateInfo(info)
})

// ----- global keyboard shortcuts -----
// Views register their own handlers on `document` (fires before this window listener) and
// call e.preventDefault() for keys they consume; consumed events are ignored here.
function onKeydown(e: KeyboardEvent) {
  if (e.defaultPrevented || ui.modalDepth > 0 || e.isComposing || e.keyCode === 229) return
  if (isModPressed(e) && !e.shiftKey && !e.altKey) {
    const item = navItems.find((n) => n.key === e.key)
    if (item) {
      e.preventDefault()
      app.navigate(item.id)
      return
    }
    if (e.key === ',') {
      e.preventDefault()
      app.navigate('settings')
      return
    }
  }
  // Esc hides the window (even from inputs) unless a view consumed it (e.g. clearing a search).
  if (e.key === 'Escape') {
    e.preventDefault()
    windowApi.hide().catch(() => {})
  }
}

// Refresh accessibility status when the window regains focus (user may have just granted it).
function onFocus() {
  if (app.incognito) app.syncIncognito()
  if (settings.platform.os === 'darwin' && !settings.platform.accessibilityGranted) settings.refreshPlatform()
}

const NON_TEXT_INPUT_TYPES = new Set([
  'button',
  'checkbox',
  'color',
  'file',
  'hidden',
  'image',
  'radio',
  'range',
  'reset',
  'submit',
])

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  if (target.isContentEditable) return true
  if (target.tagName === 'TEXTAREA') return true
  if (target.tagName === 'INPUT') {
    return !NON_TEXT_INPUT_TYPES.has((target as HTMLInputElement).type.toLowerCase())
  }
  return false
}

// Suppress browser-like default context menu (e.g. WKWebView "Reload") while keeping
// custom app menus, text-input editing menus, and right-clicking selected text intact.
function onContextMenu(e: MouseEvent) {
  if (e.defaultPrevented || isEditableTarget(e.target)) return
  const selection = window.getSelection()
  if (
    selection &&
    !selection.isCollapsed &&
    selection.toString().length > 0 &&
    e.target instanceof Node &&
    selection.containsNode(e.target, true)
  ) {
    return
  }
  e.preventDefault()
}

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  window.addEventListener('focus', onFocus)
  window.addEventListener('contextmenu', onContextMenu)
  await Promise.all([settings.load(), app.init()])
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('focus', onFocus)
  window.removeEventListener('contextmenu', onContextMenu)
})
</script>

<template>
  <div class="flex h-full w-full overflow-hidden bg-app text-fg">
    <!-- Sidebar: icon + label rows; collapses to icons only below the lg breakpoint -->
    <aside class="flex w-14 shrink-0 flex-col border-r border-line bg-surface/60 px-2 py-3 lg:w-44">
      <div class="mb-4 flex h-9 items-center gap-2.5 px-0.5 max-lg:justify-center" :title="t('common.appName')">
        <img
          :src="logo64"
          :alt="t('common.appName')"
          class="size-8 shrink-0 select-none object-contain"
          draggable="false"
        />
        <span class="truncate text-sm font-semibold tracking-tight max-lg:hidden">{{ t('common.appName') }}</span>
      </div>

      <nav class="flex flex-1 flex-col gap-0.5">
        <button
          v-for="item in navItems"
          :key="item.id"
          class="sidebar-item"
          :class="app.activeTab === item.id ? 'bg-accent-soft font-medium text-fg' : 'text-muted hover:bg-hover hover:text-fg'"
          :title="`${t('common.nav.' + item.id)} (${modKey()}${item.key})`"
          @click="app.navigate(item.id)"
        >
          <component :is="item.icon" class="size-4 shrink-0" />
          <span class="truncate max-lg:hidden">{{ t('common.nav.' + item.id) }}</span>
        </button>
      </nav>

      <div class="flex flex-col gap-0.5">
        <button
          class="sidebar-item"
          :class="app.incognito ? 'bg-warning-soft text-warning' : 'text-muted hover:bg-hover hover:text-fg'"
          :title="app.incognito ? t('common.incognito.on') : t('common.incognito.off')"
          @click="app.toggleIncognito()"
        >
          <EyeOff v-if="app.incognito" class="size-4 shrink-0" />
          <Eye v-else class="size-4 shrink-0" />
          <span class="truncate max-lg:hidden">{{ t('common.incognito.label') }}</span>
        </button>
        <button
          class="sidebar-item text-muted hover:bg-hover hover:text-fg"
          :title="`${t('common.theme.label')}: ${t('common.theme.' + settings.appearance.theme)}`"
          @click="cycleTheme"
        >
          <component :is="themeIcon" class="size-4 shrink-0" />
          <span class="truncate max-lg:hidden">{{ t('common.theme.' + settings.appearance.theme) }}</span>
        </button>
        <button
          class="sidebar-item text-muted hover:bg-hover hover:text-fg"
          :title="`${t('common.language.label')}: ${currentLocaleLabel}`"
          @click="cycleLanguage"
        >
          <Languages class="size-4 shrink-0" />
          <span class="truncate max-lg:hidden">{{ currentLocaleLabel }}</span>
        </button>
        <button
          v-if="app.version"
          type="button"
          class="mt-1.5 flex w-full items-center gap-1.5 rounded-md px-2.5 py-1 text-[0.625rem] transition-colors hover:bg-hover max-lg:justify-center max-lg:px-0"
          :class="app.hasUpdate ? 'font-medium text-fg' : 'text-subtle hover:text-muted'"
          :title="
            app.hasUpdate
              ? t('common.update.availableTitle', { version: `v${app.updateInfo?.latestVersion}` })
              : `v${app.version}`
          "
          @click="openAboutSettings"
        >
          <span class="truncate tabular-nums">v{{ app.version }}</span>
          <span
            v-if="app.hasUpdate"
            class="size-1.5 shrink-0 rounded-full bg-danger ring-2 ring-danger/20"
            aria-hidden="true"
          />
          <span
            v-if="app.hasUpdate"
            class="ml-auto shrink-0 rounded bg-danger-soft px-1 py-0.5 text-[0.5625rem] font-semibold leading-none text-danger max-lg:hidden"
          >
            {{ t('common.update.badge') }}
          </span>
        </button>
      </div>
    </aside>

    <!-- Main -->
    <main class="flex min-w-0 flex-1 flex-col">
      <div
        v-if="app.incognito"
        class="flex shrink-0 items-center gap-2 border-b border-line bg-warning-soft px-4 py-1.5 text-xs font-medium text-warning"
      >
        <EyeOff class="size-3.5" />
        <span class="flex-1">{{ t('common.incognito.on') }}</span>
        <button class="btn btn-xs btn-ghost text-warning" @click="app.toggleIncognito()">{{ t('common.incognito.turnOff') }}</button>
      </div>
      <div
        v-if="showA11yBanner"
        class="flex shrink-0 items-center gap-2 border-b border-line bg-info-soft px-4 py-1.5 text-xs text-info"
      >
        <ShieldAlert class="size-3.5 shrink-0" />
        <span class="flex-1">{{ t('common.accessibility.banner') }}</span>
        <button class="btn btn-xs btn-primary" @click="settings.requestAccessibility()">{{ t('common.accessibility.request') }}</button>
        <button class="btn btn-xs btn-ghost text-info" @click="openAboutSettings">{{ t('common.nav.settings') }}</button>
        <button class="rounded p-0.5 hover:bg-hover" @click="a11yDismissed = true"><X class="size-3.5" /></button>
      </div>

      <div class="relative min-h-0 flex-1">
        <KeepAlive>
          <component :is="views[app.activeTab]" :key="app.activeTab" class="absolute inset-0" />
        </KeepAlive>
      </div>
    </main>

    <CommandFormDialog />
    <ConfirmDialog />
    <Toasts />
  </div>
</template>
