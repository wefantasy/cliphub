import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  commandApi,
  errorMessage,
  onBackendEvent,
  type Command,
  type CommandFolder,
  type ExecutionLog,
  type ExecutionResult,
} from '@/api'
import { i18n } from '@/i18n'
import { truncate } from '@/utils/format'
import { useAppStore } from './app'
import { useUiStore } from './ui'
import { searchScore, toFolderPayload, toSavePayload, type FolderFilter } from '@/views/commands/commandMeta'

const MAX_LOGS = 200

/** Command library state: folders, commands, execution logs, selection and running. */
export const useCommandsStore = defineStore('commands', () => {
  const folders = ref<CommandFolder[]>([])
  const commands = ref<Command[]>([])
  const logs = ref<ExecutionLog[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const logsLoading = ref(false)
  const logsLoaded = ref(false)
  const selectedId = ref<string | null>(null)
  const folderFilter = ref<FolderFilter>('all')
  const query = ref('')
  /** Ids of commands currently executing (prevents double runs, shows spinners). */
  const running = ref<Set<string>>(new Set())
  /** Id of the command currently being dragged onto a sidebar folder. */
  const draggingId = ref<string | null>(null)
  /** Folder currently hovered during a command drag ('' = uncategorized, null = none). */
  const dropTarget = ref<string | null>(null)
  /** Folder that just received a dropped command (triggers the confirmation flash). */
  const justDroppedFolder = ref<string | null>(null)
  let dropFlashTimer: ReturnType<typeof setTimeout> | undefined

  function flashDrop(folderId: string) {
    clearTimeout(dropFlashTimer)
    justDroppedFolder.value = folderId
    dropFlashTimer = setTimeout(() => {
      justDroppedFolder.value = null
    }, 600)
  }

  const folderById = computed(() => new Map(folders.value.map((f) => [f.id, f])))

  function inFilter(cmd: Command, filter: FolderFilter): boolean {
    if (filter === 'all') return true
    if (filter === 'pinned') return cmd.pinned
    if (filter === 'uncategorized') return !cmd.folderId || !folderById.value.has(cmd.folderId)
    return cmd.folderId === filter.slice('folder:'.length)
  }

  const counts = computed(() => {
    const byFolder = new Map<string, number>()
    let pinned = 0
    let uncategorized = 0
    for (const c of commands.value) {
      if (c.pinned) pinned++
      if (c.folderId && folderById.value.has(c.folderId)) byFolder.set(c.folderId, (byFolder.get(c.folderId) ?? 0) + 1)
      else uncategorized++
    }
    return { all: commands.value.length, pinned, uncategorized, byFolder }
  })

  /** Commands visible in the list: folder filter + search, pinned first (backend order otherwise). */
  const visible = computed<Command[]>(() => {
    const terms = query.value.trim().toLowerCase().split(/\s+/).filter(Boolean)
    const rows: { cmd: Command; score: number; idx: number }[] = []
    commands.value.forEach((cmd, idx) => {
      if (!inFilter(cmd, folderFilter.value)) return
      const score = searchScore(cmd, terms)
      if (score > 0) rows.push({ cmd, score, idx })
    })
    rows.sort((a, b) => {
      if (terms.length && a.score !== b.score) return b.score - a.score
      if (a.cmd.pinned !== b.cmd.pinned) return a.cmd.pinned ? -1 : 1
      return a.idx - b.idx
    })
    return rows.map((r) => r.cmd)
  })

  const selected = computed(() => commands.value.find((c) => c.id === selectedId.value) ?? null)

  async function load() {
    loading.value = true
    try {
      const [f, c] = await Promise.all([commandApi.listFolders(), commandApi.list()])
      folders.value = f
      commands.value = c
      loaded.value = true
      if (folderFilter.value.startsWith('folder:') && !folderById.value.has(folderFilter.value.slice(7))) {
        folderFilter.value = 'all'
      }
    } catch (e) {
      useUiStore().error(errorMessage(e))
    } finally {
      loading.value = false
    }
  }

  async function reloadCommands() {
    try {
      commands.value = await commandApi.list()
    } catch (e) {
      useUiStore().error(errorMessage(e))
    }
  }

  async function saveCommand(draft: Command): Promise<Command> {
    const saved = await commandApi.save(toSavePayload(draft))
    await reloadCommands()
    selectedId.value = saved.id
    return saved
  }

  /** Moves a command into another folder ('' = uncategorized), as done by dragging it onto the sidebar. */
  async function moveCommand(cmd: Command, folderId: string): Promise<boolean> {
    if ((cmd.folderId || '') === folderId) return false
    try {
      await commandApi.save(toSavePayload({ ...cmd, folderId }))
      await reloadCommands()
      return true
    } catch (e) {
      useUiStore().error(errorMessage(e))
      return false
    }
  }

  /** Quick toggles from the detail pane (full update with the current persisted copy). */
  async function patchCommand(cmd: Command, patch: Partial<Pick<Command, 'pinned' | 'enabled'>>) {
    try {
      await commandApi.save(toSavePayload({ ...cmd, ...patch }))
      await reloadCommands()
    } catch (e) {
      useUiStore().error(errorMessage(e))
    }
  }

  async function removeCommand(id: string) {
    try {
      const list = visible.value
      const idx = list.findIndex((c) => c.id === id)
      const neighbor = idx >= 0 ? (list[idx + 1] ?? list[idx - 1]) : undefined
      await commandApi.remove(id)
      if (selectedId.value === id) selectedId.value = neighbor?.id ?? null
      await reloadCommands()
    } catch (e) {
      useUiStore().error(errorMessage(e))
    }
  }

  async function saveFolder(folder: CommandFolder): Promise<CommandFolder> {
    const saved = await commandApi.saveFolder(toFolderPayload(folder))
    folders.value = await commandApi.listFolders()
    return saved
  }

  /** Deleting a folder keeps its commands (storage clears their folder). */
  async function deleteFolder(id: string) {
    try {
      await commandApi.deleteFolder(id)
      if (folderFilter.value === `folder:${id}`) folderFilter.value = 'all'
      await load()
    } catch (e) {
      useUiStore().error(errorMessage(e))
    }
  }

  // ----- running -----

  function setRunning(id: string, on: boolean) {
    const next = new Set(running.value)
    if (on) next.add(id)
    else next.delete(id)
    running.value = next
  }

  /**
   * Runs a command the way the user expects from the library / palette:
   * commands with form fields (explicit or {{input:…}}) open the global form dialog first.
   */
  async function run(cmd: Command) {
    if (running.value.has(cmd.id)) return
    try {
      const fields = await commandApi.extractFormFields(cmd)
      if (fields.length) {
        useAppStore().requestForm({ command: cmd, fields })
        return
      }
    } catch (e) {
      useUiStore().error(errorMessage(e))
      return
    }
    await execute(cmd, {})
  }

  /** Executes a persisted command and toasts the outcome. Never throws. */
  async function execute(cmd: Command, values: Record<string, string>): Promise<ExecutionResult | null> {
    const ui = useUiStore()
    setRunning(cmd.id, true)
    try {
      const res = await commandApi.execute(cmd.id, values)
      reportResult(cmd, res)
      if (loaded.value) reloadCommands()
      return res
    } catch (e) {
      ui.error(errorMessage(e), cmd.name)
      return null
    } finally {
      setRunning(cmd.id, false)
    }
  }

  function reportResult(cmd: Command, res: ExecutionResult) {
    const ui = useUiStore()
    const t = i18n.global.t
    if (res.status !== 'success') {
      ui.error(res.error || t(`commands.status.${res.status}`), cmd.name)
      return
    }
    // "paste" hides the window and pastes elsewhere (container.go runnerOutputDriver.Paste);
    // "notify" already raises a toast through the command:notify event.
    const mode = cmd.outputMode || 'none'
    if (mode === 'paste' || mode === 'notify') return
    const out = (res.output ?? '').replace(/\s+/g, ' ').trim()
    if (mode === 'copy' || mode === 'rewrite') {
      ui.success(out ? t('commands.run.copiedOutput', { output: truncate(out, 80) }) : t('commands.run.done'), cmd.name)
    } else {
      ui.success(out ? truncate(out, 120) : t('commands.run.done'), cmd.name)
    }
  }

  // ----- logs -----

  async function loadLogs() {
    logsLoading.value = true
    try {
      logs.value = await commandApi.listLogs(MAX_LOGS)
      logsLoaded.value = true
    } catch (e) {
      useUiStore().error(errorMessage(e))
    } finally {
      logsLoading.value = false
    }
  }

  async function clearLogs() {
    try {
      await commandApi.clearLogs()
      logs.value = []
    } catch (e) {
      useUiStore().error(errorMessage(e))
    }
  }

  // ----- import / export -----

  async function importJSON(raw: string): Promise<number> {
    const n = await commandApi.importJSON(raw)
    await load()
    return n
  }

  // Live updates: any execution (hotkey, automation, manual) appends a log and bumps use counts.
  let reloadTimer: ReturnType<typeof setTimeout> | undefined
  onBackendEvent('command:executed', (log) => {
    if (!log) return
    if (logsLoaded.value && !logs.value.some((l) => l.id === log.id)) {
      logs.value = [log, ...logs.value].slice(0, MAX_LOGS)
    }
    if (loaded.value && log.status === 'success') {
      clearTimeout(reloadTimer)
      reloadTimer = setTimeout(reloadCommands, 400)
    }
  })

  return {
    folders,
    commands,
    logs,
    loading,
    loaded,
    logsLoading,
    logsLoaded,
    selectedId,
    folderFilter,
    query,
    running,
    draggingId,
    dropTarget,
    justDroppedFolder,
    flashDrop,
    folderById,
    counts,
    visible,
    selected,
    load,
    reloadCommands,
    saveCommand,
    moveCommand,
    patchCommand,
    removeCommand,
    saveFolder,
    deleteFolder,
    run,
    execute,
    loadLogs,
    clearLogs,
    importJSON,
  }
})
