// Client-side checks for the command editor. Messages are i18n keys under commands.validation.
import type { Command } from '@/api'

export type EditorTab = 'general' | 'content' | 'inputs' | 'triggers' | 'test'

export interface EditorIssue {
  level: 'error' | 'warning'
  /** i18n key */
  message: string
  tab: EditorTab
}

/** Keyed by field: "name", "content", "actionTarget", "field:<i>:name", "trigger:<id>:pattern", … */
export type EditorIssues = Record<string, EditorIssue>

// Go's RE2 has no lookaround or backreferences: such trigger rules are skipped by the
// automation engine (regexp.Compile fails), so flag them even when JavaScript accepts them.
const RE2_UNSUPPORTED = /\(\?<?[=!]|\\[1-9]/

/** Returns an i18n key describing a problem with a Go regexp pattern, or "" when it looks fine. */
export function checkPattern(pattern: string): string {
  if (!pattern) return ''
  if (RE2_UNSUPPORTED.test(pattern)) return 'commands.validation.regexUnsupported'
  try {
    new RegExp(pattern)
  } catch {
    // Go-only syntax such as (?i) is valid in RE2 but rejected here, so this is only a warning.
    return 'commands.validation.regexInvalid'
  }
  return ''
}

export function validateDraft(d: Command): EditorIssues {
  const issues: EditorIssues = {}
  const error = (key: string, message: string, tab: EditorTab) => (issues[key] = { level: 'error', message, tab })
  const warn = (key: string, message: string, tab: EditorTab) => (issues[key] = { level: 'warning', message, tab })

  if (!d.name.trim()) error('name', 'commands.validation.nameRequired', 'general')
  if (d.kind === 'script' && !(d.content ?? '').trim()) error('content', 'commands.validation.scriptRequired', 'content')
  if (d.kind === 'action' && !(d.actionTarget ?? '').trim()) error('actionTarget', 'commands.validation.targetRequired', 'content')

  const seen = new Set<string>()
  ;(d.fields ?? []).forEach((f, i) => {
    const name = f.name.trim()
    if (!name) error(`field:${i}:name`, 'commands.validation.fieldNameRequired', 'inputs')
    else if (seen.has(name)) error(`field:${i}:name`, 'commands.validation.fieldNameDuplicate', 'inputs')
    seen.add(name)
    if (f.type === 'select' && !f.options?.length) warn(`field:${i}:options`, 'commands.validation.selectOptions', 'inputs')
  })

  const hotkeys = new Set<string>()
  for (const tr of d.triggers ?? []) {
    if (tr.type === 'hotkey') {
      const hk = (tr.hotkey ?? '').toLowerCase()
      if (!hk) warn(`trigger:${tr.id}:hotkey`, 'commands.validation.hotkeyMissing', 'triggers')
      else if (hotkeys.has(hk)) warn(`trigger:${tr.id}:hotkey`, 'commands.validation.hotkeyDuplicate', 'triggers')
      hotkeys.add(hk)
    }
    if (tr.type === 'clipboard_change' || tr.type === 'keyword_rewrite') {
      const problem = checkPattern(tr.pattern ?? '')
      if (problem) warn(`trigger:${tr.id}:pattern`, problem, 'triggers')
    }
  }
  return issues
}
