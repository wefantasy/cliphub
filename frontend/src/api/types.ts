// Hand-written mirrors of the Go domain types (internal/domain, internal/service).
// We use string-literal unions instead of the generated TS enums so that UI code
// can use plain literals; src/api/index.ts casts at the binding boundary.

// ---------- Clipboard ----------

export type ContentType = 'text' | 'html' | 'rtf' | 'image' | 'files'
export const CONTENT_TYPES: ContentType[] = ['text', 'html', 'rtf', 'image', 'files']

export type ContentKind =
  | 'plain'
  | 'url'
  | 'color'
  | 'json'
  | 'code'
  | 'email'
  | 'path'
  | 'image_path'
  | 'markdown'
  | 'xml'
  | 'phone'
export const CONTENT_KINDS: ContentKind[] = [
  'plain', 'url', 'color', 'json', 'code', 'email', 'path', 'image_path', 'markdown', 'xml', 'phone',
]

export interface FileEntry {
  path: string
  name: string
  size: number
  isDir: boolean
  ext?: string
  mimeType?: string
}

export interface ClipboardItem {
  id: string
  contentType: ContentType
  contentKind: ContentKind
  textContent?: string
  htmlContent?: string
  rtfContent?: string
  imagePath?: string
  thumbnailPath?: string
  imageWidth?: number
  imageHeight?: number
  imageFormat?: string
  files?: FileEntry[] | null
  preview: string
  contentHash: string
  byteSize: number
  charCount: number
  lineCount: number
  sourceApp?: string
  sourceAppName?: string
  sourceTitle?: string
  pinned: boolean
  favorite: boolean
  useCount: number
  lastUsedAt?: string | null
  createdAt: string // RFC3339
  updatedAt: string
  expiresAt?: string | null
}

export interface ClipboardFilter {
  query?: string
  contentTypes?: ContentType[]
  contentKinds?: ContentKind[]
  sourceApp?: string
  pinnedOnly?: boolean
  favoriteOnly?: boolean
  startTime?: string | null // RFC3339
  endTime?: string | null
  limit?: number
  offset?: number
}

export interface ListItemsResult {
  items: ClipboardItem[]
  total: number
}

export interface AppUsageStat {
  app: string
  appName: string
  count: number
}

export interface ClipboardStats {
  totalItems: number
  pinnedCount: number
  favoriteCount: number
  totalBytes: number
  byContentType: Partial<Record<ContentType, number>>
  byContentKind: Partial<Record<ContentKind, number>>
  topSourceApps?: AppUsageStat[] | null
}

// ---------- Commands ----------

export type CommandKind = 'snippet' | 'template' | 'script' | 'action'
export const COMMAND_KINDS: CommandKind[] = ['snippet', 'template', 'script', 'action']

export type ScriptLang = 'shell' | 'powershell' | 'applescript' | 'python' | 'javascript'
export const SCRIPT_LANGS: ScriptLang[] = ['shell', 'powershell', 'applescript', 'python', 'javascript']

/** Only meaningful for javascript scripts: "embedded" (goja, default) or "node". */
export type RuntimeMode = '' | 'embedded' | 'node'

export type ActionKind = 'open_url' | 'launch_app' | 'http' | 'simulate_keys'
export const ACTION_KINDS: ActionKind[] = ['open_url', 'launch_app', 'http', 'simulate_keys']

export type TriggerType = 'hotkey' | 'clipboard_change' | 'keyword_rewrite' | 'manual'
export const TRIGGER_TYPES: TriggerType[] = ['hotkey', 'clipboard_change', 'keyword_rewrite', 'manual']

/** Runner output modes (internal/runner/runner.go applyOutputMode). "" behaves like "none". */
export type OutputMode = '' | 'paste' | 'copy' | 'rewrite' | 'notify' | 'none'
export const OUTPUT_MODES: Exclude<OutputMode, ''>[] = ['paste', 'copy', 'rewrite', 'notify', 'none']

export interface TriggerRule {
  id: string
  type: TriggerType
  enabled: boolean
  hotkey?: string
  keyword?: string
  pattern?: string // Go regexp syntax
  contentTypes?: ContentType[] | null
  sourceApps?: string[] | null
  autoPaste: boolean
}

export type FormFieldType = 'text' | 'textarea' | 'select' | 'number' | 'checkbox' | 'date'
export const FORM_FIELD_TYPES: FormFieldType[] = ['text', 'textarea', 'select', 'number', 'checkbox', 'date']

export interface FormField {
  name: string
  label: string
  type: FormFieldType
  defaultValue?: string
  placeholder?: string
  required: boolean
  options?: string[] | null
}

export interface Command {
  id: string
  folderId?: string
  name: string
  description?: string
  icon?: string
  kind: CommandKind
  content?: string
  scriptLang?: ScriptLang | ''
  runtimeMode?: RuntimeMode
  actionKind?: ActionKind | ''
  actionTarget?: string
  actionMethod?: string
  actionHeaders?: Record<string, string> | null
  actionBody?: string
  workingDir?: string
  timeoutSeconds?: number
  fields?: FormField[] | null
  triggers?: TriggerRule[] | null
  outputMode?: OutputMode
  tags?: string[] | null
  enabled: boolean
  pinned: boolean
  sortOrder: number
  useCount: number
  lastUsedAt?: string | null
  createdAt: string
  updatedAt: string
}

export interface CommandFolder {
  id: string
  parentId?: string
  name: string
  icon?: string
  color?: string
  sortOrder: number
  createdAt: string
  updatedAt: string
}

export type ExecutionStatus = 'success' | 'error' | 'timeout' | 'cancelled'

export interface ExecutionResult {
  commandId: string
  status: ExecutionStatus
  output?: string
  error?: string
  exitCode: number
  durationMs: number
  variables?: Record<string, string> | null
  executedAt: string
}

export interface ExecutionLog {
  id: string
  commandId: string
  commandName: string
  triggerType: TriggerType
  status: ExecutionStatus
  inputPreview?: string
  outputPreview?: string
  error?: string
  exitCode: number
  durationMs: number
  createdAt: string
}

/** Payload of the "command:form_requested" event (hotkey-triggered parameterized command). */
export interface CommandFormRequest {
  command: Command
  fields: FormField[]
}

// ---------- Settings ----------

export type ThemeMode = 'system' | 'light' | 'dark'
export type PasteBehavior = 'paste_and_hide' | 'copy_only' | 'paste_plain_text'
export const PASTE_BEHAVIORS: PasteBehavior[] = ['paste_and_hide', 'copy_only', 'paste_plain_text']

export interface HotkeySettings {
  toggleWindow: string
  toggleCommandPalette: string
  pasteAsPlainText: string
  popPasteQueue: string
  toggleIncognito: string
  quickPasteSlots?: string[] | null
}

export interface RetentionSettings {
  maxItems: number
  maxAgeDays: number
  maxItemSizeBytes: number
  keepPinned: boolean
  keepFavorites: boolean
  deduplicate: boolean
  saveImages: boolean
  saveFiles: boolean
  saveHtml: boolean
  saveRtf: boolean
}

export interface PrivacySettings {
  incognitoMode: boolean
  incognitoTimeoutMinutes: number
  ignoredApps?: string[] | null
  sensitivePatterns?: string[] | null
  ignoreConcealedTypes: boolean
  clearOnExit: boolean
}

export interface AppearanceSettings {
  theme: ThemeMode
  compactMode: boolean
  showTrayIcon: boolean
  showSourceApp: boolean
  /** Content (clip preview / editor) font size in px. Default 14. */
  fontSize: number
  /** Whole-UI scale in percent (100..150). Default 100. */
  uiScale: number
  /** CSS font-family for UI; "" = system default. */
  uiFont: string
  /** CSS font-family for code/monospace; "" = system default. */
  monoFont: string
  /** "en" | "zh-CN" */
  language: string
}

export interface StartupSettings {
  launchAtLogin: boolean
  startMinimized: boolean
  checkUpdates: boolean
}

export interface PasteSettings {
  defaultBehavior: PasteBehavior
  hideAfterAction: boolean
  restoreClipboardAfterPaste: boolean
  restoreDelayMs: number
  simulatePasteDelayMs: number
  /** Store clipboard content written by command paste/copy/rewrite in history. */
  recordCommandOutput: boolean
}

export interface AppSettings {
  hotkeys: HotkeySettings
  retention: RetentionSettings
  privacy: PrivacySettings
  appearance: AppearanceSettings
  startup: StartupSettings
  paste: PasteSettings
  updatedAt: string
}

export interface PlatformInfo {
  os: string // runtime.GOOS: "darwin" | "windows" | "linux"
  accessibilityGranted: boolean
}

export interface UpdateInfo {
  currentVersion: string
  latestVersion: string
  hasUpdate: boolean
  releaseName?: string
  releaseUrl?: string
  releaseNotes?: string
  publishedAt?: string
  checkedAt: string
}

// ---------- Navigation ----------

export type TabId = 'history' | 'commands' | 'settings'
export const TABS: TabId[] = ['history', 'commands', 'settings']
