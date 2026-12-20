import { ref, type Component } from 'vue'
import { Settings2, Palette, Keyboard, ClipboardList, Shield, ClipboardPaste, HardDrive, Info } from 'lucide-vue-next'

export type SettingsSectionId = 'general' | 'appearance' | 'hotkeys' | 'clipboard' | 'privacy' | 'paste' | 'storage' | 'about'

/** Left navigation of the settings screen; labels are `settings.sections.<id>.title`. */
export const SETTINGS_SECTIONS: { id: SettingsSectionId; icon: Component }[] = [
  { id: 'general', icon: Settings2 },
  { id: 'appearance', icon: Palette },
  { id: 'hotkeys', icon: Keyboard },
  { id: 'clipboard', icon: ClipboardList },
  { id: 'privacy', icon: Shield },
  { id: 'paste', icon: ClipboardPaste },
  { id: 'storage', icon: HardDrive },
  { id: 'about', icon: Info },
]

/** Selected section, remembered for the whole session (module scope survives view remounts). */
export const selectedSettingsSection = ref<SettingsSectionId>('general')

/** Backend defaults for the app-level global hotkeys (internal/domain/settings.go DefaultAppSettings). */
export const DEFAULT_APP_HOTKEYS = {
  toggleWindow: 'Alt+X',
  toggleCommandPalette: 'Alt+Shift+V',
  pasteAsPlainText: 'Ctrl+Shift+V',
  popPasteQueue: '',
  toggleIncognito: '',
} as const

export type AppHotkeyId = keyof typeof DEFAULT_APP_HOTKEYS
export const APP_HOTKEY_IDS: AppHotkeyId[] = ['toggleWindow', 'toggleCommandPalette', 'pasteAsPlainText', 'popPasteQueue', 'toggleIncognito']
