// Shared constants and pure helpers for the commands view (no Vue state here).
import type { Component } from 'vue'
import {
  Bell,
  Bookmark,
  Bot,
  Braces,
  Brackets,
  Bug,
  Calculator,
  Calendar,
  Clipboard,
  ClipboardList,
  Clock,
  Code,
  CodeXml,
  Command as CommandGlyph,
  Database,
  Dices,
  Eraser,
  FileCode,
  FileText,
  FingerprintPattern,
  Folder,
  Globe,
  Hash,
  Heart,
  Keyboard,
  Languages,
  Layers,
  Lightbulb,
  Link,
  Link2,
  ListChecks,
  Mail,
  MousePointerClick,
  Palette,
  Quote,
  Regex,
  Rocket,
  ScrollText,
  Send,
  Sparkles,
  SquareCheckBig,
  SquareTerminal,
  Star,
  StickyNote,
  Tag,
  Terminal,
  TextCursorInput,
  Timer,
  Type,
  Variable,
  WandSparkles,
  Workflow,
  Zap,
} from 'lucide-vue-next'
import type {
  Command,
  CommandFolder,
  CommandKind,
  ExecutionStatus,
  FormField,
  OutputMode,
  ScriptLang,
  TriggerRule,
  TriggerType,
} from '@/api'
import { deepClone, uid } from '@/utils/format'

/** Folder filter in the library sidebar. User folders are prefixed to avoid id clashes. */
export type FolderFilter = 'all' | 'pinned' | 'uncategorized' | `folder:${string}`

export const folderFilterOf = (folderId: string): FolderFilter => `folder:${folderId}`

export const KIND_ICONS: Record<CommandKind, Component> = {
  snippet: FileText,
  template: Braces,
  script: SquareTerminal,
  action: Zap,
}

export const TRIGGER_ICONS: Record<TriggerType, Component> = {
  hotkey: Keyboard,
  clipboard_change: Clipboard,
  keyword_rewrite: WandSparkles,
  manual: MousePointerClick,
}

/**
 * Curated lucide icons addressable by kebab-case name in Command.icon / CommandFolder.icon
 * (the backend seed data uses names like "calendar", "braces", "check-square").
 * Anything not in this map is rendered as text (emoji).
 */
export const NAMED_ICONS: Record<string, Component> = {
  bell: Bell,
  bookmark: Bookmark,
  bot: Bot,
  braces: Braces,
  brackets: Brackets,
  bug: Bug,
  calculator: Calculator,
  calendar: Calendar,
  'check-square': SquareCheckBig,
  clipboard: Clipboard,
  'clipboard-list': ClipboardList,
  clock: Clock,
  code: Code,
  'code-xml': CodeXml,
  command: CommandGlyph,
  database: Database,
  dices: Dices,
  eraser: Eraser,
  'file-code': FileCode,
  'file-text': FileText,
  fingerprint: FingerprintPattern,
  folder: Folder,
  globe: Globe,
  hash: Hash,
  heart: Heart,
  keyboard: Keyboard,
  languages: Languages,
  layers: Layers,
  lightbulb: Lightbulb,
  link: Link,
  'link-2': Link2,
  'list-checks': ListChecks,
  mail: Mail,
  palette: Palette,
  quote: Quote,
  regex: Regex,
  rocket: Rocket,
  'scroll-text': ScrollText,
  send: Send,
  sparkles: Sparkles,
  star: Star,
  'sticky-note': StickyNote,
  tag: Tag,
  terminal: Terminal,
  'text-cursor-input': TextCursorInput,
  timer: Timer,
  type: Type,
  variable: Variable,
  wand: WandSparkles,
  workflow: Workflow,
  zap: Zap,
}
export const NAMED_ICON_KEYS = Object.keys(NAMED_ICONS)

/** Preset folder colors (user data, rendered via inline style). */
export const FOLDER_COLORS = ['#3b82f6', '#8b5cf6', '#10b981', '#f59e0b', '#ef4444', '#ec4899', '#06b6d4', '#64748b']

export const STATUS_BADGE: Record<ExecutionStatus, string> = {
  success: 'badge-success',
  error: 'badge-danger',
  timeout: 'badge-warning',
  cancelled: 'badge',
}

export const HTTP_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE'] as const

/** Default output mode per kind (runner applies it after a successful run). */
export function defaultOutputMode(kind: CommandKind): Exclude<OutputMode, ''> {
  switch (kind) {
    case 'snippet':
    case 'template':
      return 'paste'
    case 'script':
      return 'copy'
    default:
      return 'none'
  }
}

export function defaultScriptLang(os: string): ScriptLang {
  return os === 'windows' ? 'powershell' : 'shell'
}

/** Only these kinds/fields go through the template resolver (internal/template/resolver.go). */
export const usesTemplateVariables = (kind: CommandKind) => kind === 'template' || kind === 'action'

// ---------------------------------------------------------------------------
// Template variable catalogue (token literals live here; labels in i18n
// under commands.vars.items.<id>).
// ---------------------------------------------------------------------------
export interface TemplateVariable {
  id: string
  token: string
}
export interface TemplateVariableGroup {
  id: 'datetime' | 'clipboard' | 'system' | 'random' | 'input'
  items: TemplateVariable[]
}
const v = (id: string, expr: string): TemplateVariable => ({ id, token: `{{${expr}}}` })
export const TEMPLATE_VARIABLE_GROUPS: TemplateVariableGroup[] = [
  {
    id: 'datetime',
    items: [
      v('date', 'date'),
      v('time', 'time'),
      v('datetime', 'datetime'),
      v('datetimeCustom', 'datetime:YYYY-MM-DD HH:mm'),
      v('timestamp', 'timestamp'),
      v('timestampMs', 'timestamp_ms'),
      v('year', 'year'),
      v('month', 'month'),
      v('day', 'day'),
      v('weekday', 'weekday'),
    ],
  },
  {
    id: 'clipboard',
    items: [
      v('clipboard', 'clipboard'),
      v('clipboardTrim', 'clipboard_trim'),
      v('clipboardUpper', 'clipboard_upper'),
      v('clipboardLower', 'clipboard_lower'),
      v('clipboardHtml', 'clipboard_html'),
    ],
  },
  {
    id: 'system',
    items: [v('selection', 'selection'), v('sourceApp', 'source_app')],
  },
  {
    id: 'random',
    items: [
      v('uuid', 'uuid'),
      v('random', 'random'),
      v('randomRange', 'random:1-100'),
      v('randomStr', 'random_str'),
      v('randomStrN', 'random_str:8'),
    ],
  },
  {
    id: 'input',
    items: [
      v('inputText', 'input:name'),
      v('inputLabeled', 'input:name|Name|text|default'),
      v('inputTextarea', 'input:notes|Notes|textarea'),
      v('inputSelect', 'input:choice|Choice|select|a|a,b,c'),
      v('inputNumber', 'input:count|Count|number|1'),
      v('inputCheckbox', 'input:flag|Flag|checkbox|false'),
      v('inputDate', 'input:day|Day|date'),
    ],
  },
]

/** Environment variables exported to scripts (internal/runner/script.go buildScriptEnv). */
export const SCRIPT_ENV_VARS = [
  { name: 'CLIPHUB_CLIPBOARD', id: 'clipboard' },
  { name: 'CLIPHUB_CLIPBOARD_HTML', id: 'clipboardHtml' },
  { name: 'CLIPHUB_SELECTION', id: 'selection' },
  { name: 'CLIPHUB_SOURCE_APP', id: 'sourceApp' },
  { name: 'CLIPHUB_TRIGGER', id: 'trigger' },
  { name: 'CLIPHUB_INPUT_<NAME>', id: 'input' },
] as const

/** Example code shown as the empty script editor placeholder (code, not translated). */
export const SCRIPT_PLACEHOLDERS: Record<ScriptLang, string> = {
  shell: 'echo "$CLIPHUB_CLIPBOARD" | tr a-z A-Z',
  powershell: '$env:CLIPHUB_CLIPBOARD.ToUpper()',
  applescript: 'return (do shell script "date")',
  python: 'import os\nprint(os.environ["CLIPHUB_CLIPBOARD"].upper())',
  javascript: 'cliphub.clipboard.toUpperCase()',
}

/** Embedded JavaScript (goja) globals (internal/runner/script.go executeEmbeddedJS). */
export const EMBEDDED_JS_API = [
  { name: 'cliphub.clipboard', id: 'clipboard' },
  { name: 'cliphub.clipboardHtml', id: 'clipboardHtml' },
  { name: 'cliphub.selection', id: 'selection' },
  { name: 'cliphub.vars.<name>', id: 'vars' },
  { name: 'cliphub.sourceApp', id: 'sourceApp' },
  { name: 'cliphub.trigger', id: 'trigger' },
  { name: 'cliphub.readEnv(key)', id: 'readEnv' },
  { name: 'console.log(…)', id: 'console' },
] as const

/** Mirrors runner/script.go sanitizeEnvName: CLIPHUB_INPUT_<NAME>. */
export function scriptEnvName(fieldName: string): string {
  return 'CLIPHUB_INPUT_' + fieldName.replace(/[^A-Za-z0-9]/g, '_').toUpperCase()
}

// ---------------------------------------------------------------------------
// Command drafts & payloads
// ---------------------------------------------------------------------------

export function newTrigger(type: TriggerType): TriggerRule {
  return { id: uid('trg_'), type, enabled: true, autoPaste: false }
}

export function newField(): FormField {
  return { name: '', label: '', type: 'text', required: false }
}

export function newCommandDraft(kind: CommandKind, opts: { folderId?: string; os: string }): Command {
  const cmd: Command = {
    id: '',
    folderId: opts.folderId ?? '',
    name: '',
    description: '',
    icon: '',
    kind,
    content: '',
    scriptLang: '',
    runtimeMode: '',
    actionKind: '',
    actionTarget: '',
    actionMethod: '',
    actionHeaders: null,
    actionBody: '',
    workingDir: '',
    timeoutSeconds: 0,
    fields: [],
    triggers: [],
    outputMode: defaultOutputMode(kind),
    tags: [],
    enabled: true,
    pinned: false,
    sortOrder: 0,
    useCount: 0,
    lastUsedAt: null,
    createdAt: '',
    updatedAt: '',
  }
  applyKindDefaults(cmd, opts.os)
  return cmd
}

/** Fills kind-specific defaults that are still empty (used when creating or switching kind). */
export function applyKindDefaults(cmd: Command, os: string) {
  if (cmd.kind === 'script') {
    if (!cmd.scriptLang) cmd.scriptLang = defaultScriptLang(os)
    if (cmd.scriptLang === 'javascript' && !cmd.runtimeMode) cmd.runtimeMode = 'embedded'
  }
  if (cmd.kind === 'action') {
    if (!cmd.actionKind) cmd.actionKind = 'open_url'
    if (!cmd.actionMethod) cmd.actionMethod = 'GET'
  }
}

/** Editable copy of a persisted command with normalized optional collections. */
export function toDraft(cmd: Command): Command {
  const d = deepClone(cmd)
  d.fields = (d.fields ?? []).map((f) => ({ ...f, options: f.options ?? [] }))
  d.triggers = (d.triggers ?? []).map((t) => ({ ...t, id: t.id || uid('trg_') }))
  d.tags = d.tags ?? []
  d.outputMode = d.outputMode ?? ''
  d.folderId = d.folderId ?? ''
  d.description = d.description ?? ''
  d.icon = d.icon ?? ''
  return d
}

/** Unsaved copy of cmd for the "Duplicate" action (hotkeys cleared: they would collide). */
export function duplicateDraft(cmd: Command, name: string): Command {
  const d = toDraft(cmd)
  d.id = ''
  d.name = name
  d.useCount = 0
  d.lastUsedAt = null
  d.createdAt = ''
  d.updatedAt = ''
  d.triggers = (d.triggers ?? []).map((t) => ({ ...t, id: uid('trg_'), hotkey: t.type === 'hotkey' ? '' : t.hotkey }))
  return d
}

export interface HeaderRow {
  key: string
  value: string
}

export function headersToRows(h: Record<string, string> | null | undefined): HeaderRow[] {
  return Object.entries(h ?? {}).map(([key, value]) => ({ key, value }))
}

export function rowsToHeaders(rows: HeaderRow[]): Record<string, string> | null {
  const out: Record<string, string> = {}
  for (const r of rows) {
    const k = r.key.trim()
    if (k) out[k] = r.value
  }
  return Object.keys(out).length ? out : null
}

/**
 * Normalizes a draft into a payload storage.CreateCommand / UpdateCommand accept:
 * - empty timestamps are omitted (Go cannot unmarshal "" into time.Time; zero → server fills now)
 * - fields not used by the kind are cleared, numbers are coerced
 */
export function toSavePayload(draft: Command): Command {
  const c = deepClone(draft)
  c.name = c.name.trim()
  c.description = (c.description ?? '').trim()
  c.icon = (c.icon ?? '').trim()
  c.timeoutSeconds = Math.max(0, Math.floor(Number(c.timeoutSeconds) || 0))
  c.sortOrder = Math.floor(Number(c.sortOrder) || 0)

  if (c.kind !== 'script') {
    c.scriptLang = ''
    c.runtimeMode = ''
    c.workingDir = ''
  } else if (c.scriptLang !== 'javascript') {
    c.runtimeMode = ''
  }
  if (c.kind !== 'action') {
    c.actionKind = ''
    c.actionTarget = ''
    c.actionMethod = ''
    c.actionHeaders = null
    c.actionBody = ''
  } else {
    c.content = ''
    if (c.actionKind !== 'http') {
      c.actionMethod = ''
      c.actionHeaders = null
      c.actionBody = ''
    } else {
      c.actionMethod = (c.actionMethod || 'GET').toUpperCase()
    }
  }

  c.fields = (c.fields ?? [])
    .filter((f) => f.name.trim())
    .map((f) => {
      const field: FormField = { ...f, name: f.name.trim(), label: f.label.trim() }
      field.options = f.type === 'select' ? (f.options ?? []).filter(Boolean) : null
      return field
    })

  c.triggers = (c.triggers ?? []).map((t) => {
    const rule: TriggerRule = { id: t.id || uid('trg_'), type: t.type, enabled: t.enabled, autoPaste: false }
    if (t.type === 'hotkey') rule.hotkey = t.hotkey ?? ''
    if (t.type === 'clipboard_change' || t.type === 'keyword_rewrite') {
      rule.keyword = t.keyword ?? ''
      rule.pattern = t.pattern ?? ''
      rule.contentTypes = t.contentTypes?.length ? t.contentTypes : null
      rule.sourceApps = t.sourceApps?.length ? t.sourceApps : null
    }
    if (t.type === 'keyword_rewrite') rule.autoPaste = t.autoPaste
    return rule
  })
  c.tags = (c.tags ?? []).filter(Boolean)

  const rec = c as unknown as Record<string, unknown>
  for (const key of ['createdAt', 'updatedAt'] as const) if (!c[key]) delete rec[key]
  if (!c.lastUsedAt) delete rec.lastUsedAt
  return c
}

/** Folder payload for storage.CreateFolder / UpdateFolder (same timestamp rule as commands). */
export function toFolderPayload(folder: CommandFolder): CommandFolder {
  const f = deepClone(folder)
  f.name = f.name.trim()
  const rec = f as unknown as Record<string, unknown>
  for (const key of ['createdAt', 'updatedAt'] as const) if (!f[key]) delete rec[key]
  return f
}

/** Starter ideas shown in the empty library; names/descriptions in i18n (commands.examples.<id>). */
export interface CommandExample {
  id: 'dateStamp' | 'formatJson' | 'openLink' | 'meetingNote'
  kind: CommandKind
  icon: string
  apply: (d: Command) => void
}
export const COMMAND_EXAMPLES: CommandExample[] = [
  { id: 'dateStamp', kind: 'template', icon: 'calendar', apply: (d) => (d.content = '{{date}} {{time}}') },
  {
    id: 'formatJson',
    kind: 'script',
    icon: 'braces',
    apply: (d) => {
      d.scriptLang = 'javascript'
      d.runtimeMode = 'embedded'
      d.content = 'JSON.stringify(JSON.parse(cliphub.clipboard), null, 2)'
      d.outputMode = 'paste'
    },
  },
  {
    id: 'openLink',
    kind: 'action',
    icon: 'link',
    apply: (d) => {
      d.actionKind = 'open_url'
      d.actionTarget = '{{clipboard_trim}}'
    },
  },
  {
    id: 'meetingNote',
    kind: 'template',
    icon: 'sticky-note',
    apply: (d) => (d.content = '# {{input:title|Title}}\nDate: {{date}}\n\n{{clipboard}}'),
  },
]

/** Initial form values: defaults, "false" for checkboxes, first option for required selects. */
export function initialFormValues(fields: FormField[], previous: Record<string, string> = {}): Record<string, string> {
  const out: Record<string, string> = {}
  for (const f of fields) {
    if (f.name in previous) out[f.name] = previous[f.name]
    else if (f.defaultValue) out[f.name] = f.defaultValue
    else if (f.type === 'checkbox') out[f.name] = 'false'
    else if (f.type === 'select' && f.required && f.options?.length) out[f.name] = f.options[0]
    else out[f.name] = ''
  }
  return out
}

/** Returns field name → i18n key of the validation error (empty when valid). */
export function validateFormValues(fields: FormField[], values: Record<string, string>): Record<string, string> {
  const errors: Record<string, string> = {}
  for (const f of fields) {
    const v = values[f.name] ?? ''
    if (f.required && (f.type === 'checkbox' ? v !== 'true' : !v.trim())) errors[f.name] = 'commands.form.required'
    else if (f.type === 'number' && v.trim() && Number.isNaN(Number(v))) errors[f.name] = 'commands.form.notNumber'
  }
  return errors
}

/** Case-insensitive multi-term search over name/description/tags/content. Returns 0 for no match. */
export function searchScore(cmd: Command, terms: string[]): number {
  if (!terms.length) return 1
  const name = cmd.name.toLowerCase()
  const hay = [cmd.description, ...(cmd.tags ?? []), cmd.content, cmd.actionTarget].filter(Boolean).join('\n').toLowerCase()
  let score = 0
  for (const term of terms) {
    if (name.startsWith(term)) score += 4
    else if (name.includes(term)) score += 3
    else if (hay.includes(term)) score += 1
    else return 0
  }
  return score
}

/** Short one-line summary of what a command does (list rows / detail). */
export function commandPreview(cmd: Command): string {
  if (cmd.kind === 'action') return cmd.actionTarget ?? ''
  return (cmd.content ?? '').replace(/\s+/g, ' ').trim()
}

export const firstHotkey = (cmd: Command): string =>
  (cmd.triggers ?? []).find((t) => t.type === 'hotkey' && t.enabled && t.hotkey)?.hotkey ?? ''
