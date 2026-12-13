// Hotkey helpers matching the backend parser (internal/platform/hotkey_parse.go).
// Backend format: "Mod+Mod+Key", modifiers Ctrl|Alt|Shift|Cmd/Super, keys A-Z 0-9 F1-F24 and
// named keys (Space, Enter, Up, ...). "+" cannot be a key (use "=").

let platformOS = (navigator.userAgent.includes('Mac') ? 'darwin' : navigator.userAgent.includes('Win') ? 'windows' : 'linux')

export function setHotkeyPlatform(os: string) {
  platformOS = os
}

export const isMac = () => platformOS === 'darwin'

const CODE_MAP: Record<string, string> = {
  Space: 'Space',
  Enter: 'Enter',
  NumpadEnter: 'Enter',
  Tab: 'Tab',
  Escape: 'Escape',
  Backspace: 'Backspace',
  Delete: 'Delete',
  Insert: 'Insert',
  Home: 'Home',
  End: 'End',
  PageUp: 'PageUp',
  PageDown: 'PageDown',
  ArrowUp: 'Up',
  ArrowDown: 'Down',
  ArrowLeft: 'Left',
  ArrowRight: 'Right',
  Minus: '-',
  Equal: '=',
  Comma: ',',
  Period: '.',
  Slash: '/',
  Backslash: '\\',
  Semicolon: ';',
  Quote: "'",
  BracketLeft: '[',
  BracketRight: ']',
  Backquote: '`',
}

function keyFromEvent(e: KeyboardEvent): string | null {
  const code = e.code
  if (/^Key[A-Z]$/.test(code)) return code.slice(3)
  if (/^Digit[0-9]$/.test(code)) return code.slice(5)
  if (/^Numpad[0-9]$/.test(code)) return code.slice(6)
  if (/^F([1-9]|1[0-9]|2[0-4])$/.test(code)) return code
  return CODE_MAP[code] ?? null
}

const MODIFIER_CODES = new Set([
  'ShiftLeft', 'ShiftRight', 'ControlLeft', 'ControlRight', 'AltLeft', 'AltRight', 'MetaLeft', 'MetaRight', 'OSLeft', 'OSRight',
])

/**
 * Converts a keydown event into a backend hotkey string.
 * Returns null while only modifiers are held or when the key is unsupported.
 */
export function hotkeyFromEvent(e: KeyboardEvent): string | null {
  if (MODIFIER_CODES.has(e.code)) return null
  const key = keyFromEvent(e)
  if (!key) return null
  const parts: string[] = []
  if (e.ctrlKey) parts.push('Ctrl')
  if (e.altKey) parts.push('Alt')
  if (e.shiftKey) parts.push('Shift')
  if (e.metaKey) parts.push(isMac() ? 'Cmd' : 'Super')
  parts.push(key)
  return parts.join('+')
}

/** Splits a hotkey into display tokens, e.g. "Cmd+Shift+V" → ["⌘", "⇧", "V"] on macOS. */
export function hotkeyTokens(hotkey: string | null | undefined): string[] {
  if (!hotkey) return []
  const mac = isMac()
  return hotkey
    .split('+')
    .map((p) => p.trim())
    .filter(Boolean)
    .map((p) => {
      const l = p.toLowerCase()
      if (['ctrl', 'control', 'ctl'].includes(l)) return mac ? '⌃' : 'Ctrl'
      if (['alt', 'option', 'opt'].includes(l)) return mac ? '⌥' : 'Alt'
      if (l === 'shift') return mac ? '⇧' : 'Shift'
      if (['cmd', 'command', 'super', 'meta', 'win', 'windows'].includes(l)) return mac ? '⌘' : 'Win'
      if (['cmdorctrl', 'commandorcontrol'].includes(l)) return mac ? '⌘' : 'Ctrl'
      if (l === 'up') return '↑'
      if (l === 'down') return '↓'
      if (l === 'left') return '←'
      if (l === 'right') return '→'
      if (l === 'enter' || l === 'return') return mac ? '↩' : 'Enter'
      if (l === 'escape' || l === 'esc') return 'Esc'
      if (l === 'space') return 'Space'
      if (l === 'backspace') return mac ? '⌫' : 'Backspace'
      if (l === 'delete' || l === 'del') return mac ? '⌦' : 'Del'
      if (l === 'tab') return mac ? '⇥' : 'Tab'
      return p.length === 1 ? p.toUpperCase() : p
    })
}

/** "Mod" label for in-app shortcuts: ⌘ on macOS, Ctrl elsewhere. */
export const modKey = () => (isMac() ? '⌘' : 'Ctrl')

/** True when the platform primary modifier (Cmd on macOS, Ctrl elsewhere) is pressed. */
export function isModPressed(e: KeyboardEvent | MouseEvent): boolean {
  return isMac() ? e.metaKey : e.ctrlKey
}

/** True if the event target is an editable field (shortcuts should usually be ignored). */
export function isEditableTarget(t: EventTarget | null): boolean {
  const el = t as HTMLElement | null
  if (!el) return false
  const tag = el.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable
}
