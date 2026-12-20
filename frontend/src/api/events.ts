import { Events } from '@wailsio/runtime'
import { onScopeDispose, getCurrentScope } from 'vue'
import type { ClipboardItem, CommandFormRequest, ExecutionLog, TabId, UpdateInfo } from './types'

/** Backend → frontend events emitted by internal/service/container.go and main.go. */
export interface BackendEvents {
  /** A new clipboard item was captured (or a duplicate bumped). */
  'clipboard:captured': ClipboardItem
  /** Content hash currently on the OS clipboard ("" when empty/untracked). */
  'clipboard:current_changed': string
  /** Item id deleted. */
  'clipboard:deleted': string
  'clipboard:cleared': undefined
  'clipboard:stack_changed': ClipboardItem[]
  'incognito:changed': boolean
  /** Tray "Settings..." or command-palette hotkey asks the UI to switch tab. */
  'navigate:tab': TabId
  /** A hotkey triggered a command that needs a form before running. */
  'command:form_requested': CommandFormRequest
  /** An execution log was appended (any trigger). */
  'command:executed': ExecutionLog
  /** Runner output mode "notify". */
  'command:notify': { title: string; message: string }
  /** Release update check finished. */
  'update:checked': UpdateInfo
}

export type BackendEventName = keyof BackendEvents

/**
 * Subscribe to a backend event. Returns an unsubscribe function.
 * When called inside a component setup / effect scope it auto-unsubscribes on dispose.
 */
export function onBackendEvent<E extends BackendEventName>(
  name: E,
  handler: (payload: BackendEvents[E]) => void,
): () => void {
  let off: () => void = () => {}
  try {
    off = Events.On(name, (ev) => handler(ev.data as BackendEvents[E]))
  } catch (e) {
    console.warn(`[events] cannot subscribe to ${name}`, e)
  }
  if (getCurrentScope()) onScopeDispose(off)
  return off
}
