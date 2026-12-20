import { defineStore } from 'pinia'
import { computed, reactive, ref } from 'vue'
import {
  clipboardApi,
  errorMessage,
  type AppUsageStat,
  type ClipboardFilter,
  type ClipboardItem,
  type ContentKind,
  type ContentType,
} from '@/api'
import { useUiStore } from './ui'

/** Top-level list scope (maps to ClipboardFilter.pinnedOnly / favoriteOnly). */
export type HistoryScope = 'all' | 'pinned' | 'favorites'
/** Content dropdown value: "" (all), "type:<ContentType>" or "kind:<ContentKind>". */
export type HistoryContentFilter = '' | `type:${ContentType}` | `kind:${ContentKind}`

const PAGE_SIZE = 50
/** Upper bound for re-fetching the already loaded rows on refresh (window re-shown / focus). */
const REFRESH_MAX = 500
/** Full-size image data URIs are large; keep only the most recent few. */
const FULL_IMAGE_CACHE_SIZE = 12

/**
 * Mirrors the backend list order (internal/storage/clipboard_repo.go List):
 * pinned DESC, updated_at DESC, created_at DESC. Negative → a sorts before b.
 */
function compareItems(a: ClipboardItem, b: ClipboardItem): number {
  if (a.pinned !== b.pinned) return a.pinned ? -1 : 1
  const au = Date.parse(a.updatedAt) || 0
  const bu = Date.parse(b.updatedAt) || 0
  if (au !== bu) return bu - au
  const ac = Date.parse(a.createdAt) || 0
  const bc = Date.parse(b.createdAt) || 0
  return bc - ac
}

/** Clipboard history list state: filter, paging, selection, live updates, image cache, paste stack. */
export const useHistoryStore = defineStore('history', () => {
  const ui = useUiStore()

  // ----- filter -----
  const query = ref('')
  const scope = ref<HistoryScope>('all')
  const contentFilter = ref<HistoryContentFilter>('')
  const sourceApp = ref('')

  // ----- list -----
  const items = ref<ClipboardItem[]>([])
  const total = ref(0)
  const loading = ref(false)
  const loadingMore = ref(false)
  /** True once the first fetch has completed (distinguishes "empty" from "not loaded yet"). */
  const loaded = ref(false)
  let fetchSeq = 0

  // ----- selection -----
  const activeId = ref<string | null>(null)
  const activeMovedSeq = ref(0)
  const selectedIds = ref<Set<string>>(new Set())
  /** Anchor for Shift+click range selection. */
  const anchorId = ref<string | null>(null)

  // ----- misc -----
  const thumbnails = reactive(new Map<string, string>())
  const fullImages = reactive(new Map<string, string>())
  const pendingImages = new Set<string>()
  const stack = ref<ClipboardItem[]>([])
  const sourceApps = ref<AppUsageStat[]>([])
  const currentHash = ref('')
  /** Shared clock for relative timestamps (one timer for all rows). */
  const now = ref(Date.now())
  setInterval(() => (now.value = Date.now()), 60_000)

  const activeItem = computed(() => items.value.find((i) => i.id === activeId.value) ?? null)
  const hasMore = computed(() => items.value.length < total.value)
  const hasFilter = computed(
    () => query.value.trim() !== '' || scope.value !== 'all' || contentFilter.value !== '' || sourceApp.value !== '',
  )
  /** Selected items in list order. */
  const selectedItems = computed(() => items.value.filter((i) => selectedIds.value.has(i.id)))

  function buildFilter(offset: number, limit: number): ClipboardFilter {
    const f: ClipboardFilter = { limit, offset }
    const q = query.value.trim()
    if (q) f.query = q
    if (scope.value === 'pinned') f.pinnedOnly = true
    if (scope.value === 'favorites') f.favoriteOnly = true
    if (contentFilter.value.startsWith('type:')) f.contentTypes = [contentFilter.value.slice(5) as ContentType]
    if (contentFilter.value.startsWith('kind:')) f.contentKinds = [contentFilter.value.slice(5) as ContentKind]
    if (sourceApp.value) f.sourceApp = sourceApp.value
    return f
  }

  /**
   * Reloads from offset 0. `keepLoaded` re-fetches as many rows as are currently loaded
   * (used when the window is re-shown) and keeps the active item when it is still present.
   */
  async function refresh(opts: { keepLoaded?: boolean } = {}) {
    const seq = ++fetchSeq
    const limit = opts.keepLoaded ? Math.min(Math.max(items.value.length, PAGE_SIZE), REFRESH_MAX) : PAGE_SIZE
    loading.value = true
    now.value = Date.now()
    try {
      const res = await clipboardApi.list(buildFilter(0, limit))
      if (seq !== fetchSeq) return
      const ids = new Set(res.items.map((i) => i.id))
      const nextSelected = new Set([...selectedIds.value].filter((id) => ids.has(id)))
      if (nextSelected.size !== selectedIds.value.size) selectedIds.value = nextSelected
      const followTop = items.value[0]?.id === activeId.value
      items.value = res.items
      total.value = res.total
      if (!opts.keepLoaded || followTop || !activeId.value || !ids.has(activeId.value)) setActive(res.items[0]?.id ?? null)
    } catch (e) {
      if (seq === fetchSeq) ui.error(errorMessage(e))
    } finally {
      if (seq === fetchSeq) {
        loading.value = false
        loaded.value = true
      }
    }
  }

  async function loadMore() {
    if (loading.value || loadingMore.value || !hasMore.value) return
    const seq = fetchSeq
    loadingMore.value = true
    try {
      const res = await clipboardApi.list(buildFilter(items.value.length, PAGE_SIZE))
      if (seq !== fetchSeq) return
      const known = new Set(items.value.map((i) => i.id))
      const fresh = res.items.filter((i) => !known.has(i.id))
      items.value = items.value.concat(fresh)
      // An empty page means the count drifted (e.g. concurrent deletes); stop paging.
      total.value = fresh.length ? res.total : items.value.length
    } catch (e) {
      ui.error(errorMessage(e))
    } finally {
      loadingMore.value = false
    }
  }

  async function loadSourceApps() {
    try {
      const stats = await clipboardApi.stats()
      sourceApps.value = stats?.topSourceApps ?? []
    } catch {
      /* the source-app filter is optional */
    }
  }

  async function loadCurrentHash() {
    try {
      currentHash.value = (await clipboardApi.currentHash()) || ''
    } catch {
      /* optional indicator */
    }
  }

  function onCurrentChanged(hash: string) {
    currentHash.value = hash ?? ''
  }

  function resetFilters() {
    query.value = ''
    scope.value = 'all'
    contentFilter.value = ''
    sourceApp.value = ''
  }

  // ----- live updates -----

  /** Client-side approximation of buildClipboardFilterSQL (search uses token substrings instead of FTS). */
  function matchesFilter(item: ClipboardItem): boolean {
    if (scope.value === 'pinned' && !item.pinned) return false
    if (scope.value === 'favorites' && !item.favorite) return false
    if (contentFilter.value.startsWith('type:') && item.contentType !== contentFilter.value.slice(5)) return false
    if (contentFilter.value.startsWith('kind:') && item.contentKind !== contentFilter.value.slice(5)) return false
    if (sourceApp.value && item.sourceApp !== sourceApp.value && item.sourceAppName !== sourceApp.value) return false
    const q = query.value.trim().toLowerCase()
    if (q) {
      const hay = [item.preview, item.textContent, item.sourceAppName].filter(Boolean).join('\n').toLowerCase()
      if (!q.split(/\s+/).every((token) => hay.includes(token))) return false
    }
    return true
  }

  /** Inserts at its sorted position; skipped when it would land beyond the loaded page. */
  function insertSorted(list: ClipboardItem[], item: ClipboardItem, fullyLoaded: boolean) {
    const idx = list.findIndex((other) => compareItems(item, other) < 0)
    if (idx >= 0) list.splice(idx, 0, item)
    else if (fullyLoaded) list.push(item)
  }

  function onCaptured(item: ClipboardItem) {
    if (!item?.id) return
    now.value = Date.now()
    const list = items.value.slice()
    // When the top row is active (the usual state after re-showing the window), keep following the newest item.
    const followTop = !activeId.value || list[0]?.id === activeId.value
    const existing = list.findIndex((i) => i.id === item.id)
    const matches = matchesFilter(item)
    if (existing >= 0) {
      list.splice(existing, 1)
      if (matches) insertSorted(list, item, true)
      else total.value = Math.max(0, total.value - 1)
    } else if (matches) {
      insertSorted(list, item, !hasMore.value)
      total.value++
    } else {
      return
    }
    items.value = list
    if (followTop || !list.some((i) => i.id === activeId.value)) setActive(list[0]?.id ?? null)
  }

  /** Removes an item locally, moving the active row to its neighbour. Returns true when it was present. */
  function removeLocal(id: string): boolean {
    const idx = items.value.findIndex((i) => i.id === id)
    if (idx < 0) return false
    const list = items.value.slice()
    list.splice(idx, 1)
    items.value = list
    total.value = Math.max(0, total.value - 1)
    if (selectedIds.value.has(id)) {
      const next = new Set(selectedIds.value)
      next.delete(id)
      selectedIds.value = next
    }
    if (activeId.value === id) activeId.value = (list[idx] ?? list[idx - 1])?.id ?? null
    thumbnails.delete(id)
    fullImages.delete(id)
    return true
  }

  function onDeleted(id: string) {
    removeLocal(id)
  }

  function onCleared() {
    thumbnails.clear()
    fullImages.clear()
    selectedIds.value = new Set()
    refresh()
    loadSourceApps()
  }

  // ----- optimistic mutations -----

  function snapshot() {
    return { items: items.value, total: total.value, activeId: activeId.value }
  }
  function restore(s: ReturnType<typeof snapshot>) {
    items.value = s.items
    total.value = s.total
    activeId.value = s.activeId
  }

  /** Replaces an item with `patch` applied, re-sorting and dropping it when it leaves the filter. */
  function patchLocal(id: string, patch: Partial<ClipboardItem>) {
    const list = items.value.slice()
    const idx = list.findIndex((i) => i.id === id)
    if (idx < 0) return
    const next = { ...list[idx], ...patch }
    list.splice(idx, 1)
    if (matchesFilter(next)) insertSorted(list, next, true)
    else total.value = Math.max(0, total.value - 1)
    items.value = list
    if (activeId.value === id && !list.some((i) => i.id === id)) activeId.value = (list[idx] ?? list[idx - 1])?.id ?? null
  }

  /** Reflects server-side IncrementUseCount (useCount++, lastUsedAt, updatedAt) immediately in the list. */
  function markUsed(id: string) {
    const existing = items.value.find((i) => i.id === id)
    if (!existing) return
    const latestSameGroup = items.value.reduce(
      (max, i) => (i.pinned === existing.pinned ? Math.max(max, Date.parse(i.updatedAt) || 0) : max),
      0,
    )
    const tsMs = Math.max(Date.now(), latestSameGroup + 1)
    const ts = new Date(tsMs).toISOString()
    now.value = tsMs
    patchLocal(id, {
      useCount: (existing.useCount ?? 0) + 1,
      lastUsedAt: ts,
      updatedAt: ts,
    })
    if (id === activeId.value) activeMovedSeq.value++
  }

  async function setPinned(item: ClipboardItem, pinned: boolean) {
    const prev = snapshot()
    // SetPinned bumps updated_at server-side, which moves the row to the top of its group.
    patchLocal(item.id, { pinned, updatedAt: new Date().toISOString() })
    try {
      await clipboardApi.setPinned(item.id, pinned)
    } catch (e) {
      restore(prev)
      ui.error(errorMessage(e))
    }
  }

  async function setFavorite(item: ClipboardItem, favorite: boolean) {
    const prev = snapshot()
    patchLocal(item.id, { favorite, updatedAt: new Date().toISOString() })
    try {
      await clipboardApi.setFavorite(item.id, favorite)
    } catch (e) {
      restore(prev)
      ui.error(errorMessage(e))
    }
  }

  async function remove(id: string): Promise<boolean> {
    const prev = snapshot()
    removeLocal(id)
    try {
      await clipboardApi.remove(id)
      return true
    } catch (e) {
      restore(prev)
      ui.error(errorMessage(e))
      return false
    }
  }

  /** Deletes several items; returns the number actually deleted. */
  async function removeMany(ids: string[]): Promise<number> {
    ids.forEach(removeLocal)
    const results = await Promise.allSettled(ids.map((id) => clipboardApi.remove(id)))
    const failed = results.filter((r) => r.status === 'rejected') as PromiseRejectedResult[]
    if (failed.length) {
      ui.error(errorMessage(failed[0].reason))
      await refresh({ keepLoaded: true })
    }
    return ids.length - failed.length
  }

  // ----- selection -----

  function setActive(id: string | null) {
    activeId.value = id
    anchorId.value = id
  }

  /** Plain click: single active row, multi-selection cleared. */
  function selectSingle(id: string) {
    if (selectedIds.value.size) selectedIds.value = new Set()
    setActive(id)
  }

  /** Mod+click: toggle membership (seeded with the active row on first use). */
  function toggleSelected(id: string) {
    const next = new Set(selectedIds.value)
    if (next.size === 0 && activeId.value && activeId.value !== id) next.add(activeId.value)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    selectedIds.value = next
    activeId.value = id
    anchorId.value = id
  }

  /** Shift+click: select the range between the anchor and `id` (list order). */
  function selectRange(id: string) {
    const anchor = anchorId.value ?? activeId.value
    const from = items.value.findIndex((i) => i.id === anchor)
    const to = items.value.findIndex((i) => i.id === id)
    if (from < 0 || to < 0) return selectSingle(id)
    const [a, b] = from < to ? [from, to] : [to, from]
    selectedIds.value = new Set(items.value.slice(a, b + 1).map((i) => i.id))
    activeId.value = id
  }

  function clearSelection() {
    selectedIds.value = new Set()
  }

  /** Moves the active row by `delta` (clamped). Returns the new index. */
  function moveActive(delta: number): number {
    const list = items.value
    if (!list.length) return -1
    const cur = list.findIndex((i) => i.id === activeId.value)
    const target = cur < 0 ? (Number.isFinite(delta) ? 0 : delta) : cur + delta
    const idx = Math.min(list.length - 1, Math.max(0, target))
    setActive(list[idx].id)
    return idx
  }

  // ----- images -----

  const IMAGE_FILE_EXT_RE = /\.(?:png|jpe?g|gif|webp|bmp|tiff?|heic|heif|avif|svg)$/i

  function isSingleImageFile(item: ClipboardItem): boolean {
    return (
      item.contentType === 'files' &&
      Array.isArray(item.files) &&
      item.files.length === 1 &&
      !item.files[0].isDir &&
      IMAGE_FILE_EXT_RE.test(item.files[0].path)
    )
  }

  /**
   * True when a row can show a picture: a stored image, or text / single file entry that points
   * at a local image file.
   */
  function hasPreview(item: ClipboardItem): boolean {
    return item.contentType === 'image' || item.contentKind === 'image_path' || isSingleImageFile(item)
  }

  /** Loads the URI behind a preview; stored blobs always take precedence over local path fallback. */
  function previewURI(item: ClipboardItem, thumbnail: boolean): Promise<string> {
    if (item.contentType === 'image' && (item.imagePath || item.thumbnailPath)) {
      return clipboardApi.imageDataURI(item.id, thumbnail)
    }
    if (item.contentKind === 'image_path' || isSingleImageFile(item)) {
      return clipboardApi.pathImageDataURI(item.id)
    }
    return clipboardApi.imageDataURI(item.id, thumbnail)
  }

  async function ensureThumbnail(item: ClipboardItem) {
    const id = item.id
    const key = `t:${id}`
    if (thumbnails.has(id) || pendingImages.has(key)) return
    pendingImages.add(key)
    try {
      thumbnails.set(id, await previewURI(item, true))
    } catch {
      thumbnails.set(id, '')
    } finally {
      pendingImages.delete(key)
    }
  }

  async function ensureFullImage(item: ClipboardItem) {
    const id = item.id
    const key = `f:${id}`
    if (fullImages.has(id) || pendingImages.has(key)) return
    pendingImages.add(key)
    try {
      const uri = await previewURI(item, false)
      fullImages.set(id, uri)
      while (fullImages.size > FULL_IMAGE_CACHE_SIZE) {
        const oldest = fullImages.keys().next().value
        if (oldest === undefined) break
        fullImages.delete(oldest)
      }
    } catch {
      fullImages.set(id, '')
    } finally {
      pendingImages.delete(key)
    }
  }

  // ----- paste queue -----

  function onStackChanged(next: ClipboardItem[]) {
    stack.value = next ?? []
  }

  async function loadStack() {
    try {
      stack.value = await clipboardApi.getStack()
    } catch (e) {
      ui.error(errorMessage(e))
    }
  }

  /** Appends to the paste queue; returns the new queue length or -1 on error. */
  async function enqueue(ids: string[]): Promise<number> {
    if (!ids.length) return -1
    try {
      stack.value = await clipboardApi.enqueueStack(ids)
      return stack.value.length
    } catch (e) {
      ui.error(errorMessage(e))
      return -1
    }
  }

  /** Pops & pastes the next queue item; returns false when the queue was empty or on error. */
  async function popAndPaste(): Promise<boolean> {
    try {
      const popped = await clipboardApi.popAndPasteStack()
      if (popped?.id) onCaptured(popped)
      await loadStack()
      return popped != null
    } catch (e) {
      ui.error(errorMessage(e))
      await loadStack()
      return false
    }
  }

  async function reverseStack(): Promise<boolean> {
    if (stack.value.length < 2) return false
    const prev = stack.value.slice()
    stack.value = prev.slice().reverse()
    try {
      stack.value = await clipboardApi.reverseStack()
      return true
    } catch (e) {
      stack.value = prev
      ui.error(errorMessage(e))
      return false
    }
  }

  async function moveStackItem(fromIndex: number, toIndex: number): Promise<boolean> {
    const n = stack.value.length
    if (fromIndex === toIndex || fromIndex < 0 || fromIndex >= n || toIndex < 0 || toIndex >= n) return false
    const prev = stack.value.slice()
    const next = prev.slice()
    const [moved] = next.splice(fromIndex, 1)
    next.splice(toIndex, 0, moved)
    stack.value = next
    try {
      stack.value = await clipboardApi.moveStackItem(fromIndex, toIndex)
      return true
    } catch (e) {
      stack.value = prev
      ui.error(errorMessage(e))
      return false
    }
  }

  async function removeStackItem(index: number): Promise<boolean> {
    if (index < 0 || index >= stack.value.length) return false
    const prev = stack.value.slice()
    const next = prev.slice()
    next.splice(index, 1)
    stack.value = next
    try {
      stack.value = await clipboardApi.removeStackItem(index)
      return true
    } catch (e) {
      stack.value = prev
      ui.error(errorMessage(e))
      return false
    }
  }

  async function clearStack(): Promise<boolean> {
    try {
      await clipboardApi.clearStack()
      stack.value = []
      return true
    } catch (e) {
      ui.error(errorMessage(e))
      return false
    }
  }

  return {
    query,
    scope,
    contentFilter,
    sourceApp,
    items,
    total,
    loading,
    loadingMore,
    loaded,
    activeId,
    activeMovedSeq,
    selectedIds,
    thumbnails,
    fullImages,
    stack,
    sourceApps,
    currentHash,
    now,
    activeItem,
    hasMore,
    hasFilter,
    selectedItems,
    refresh,
    loadMore,
    loadSourceApps,
    loadCurrentHash,
    resetFilters,
    onCaptured,
    onCurrentChanged,
    onDeleted,
    onCleared,
    markUsed,
    setPinned,
    setFavorite,
    remove,
    removeMany,
    setActive,
    selectSingle,
    toggleSelected,
    selectRange,
    clearSelection,
    moveActive,
    hasPreview,
    ensureThumbnail,
    ensureFullImage,
    loadStack,
    onStackChanged,
    enqueue,
    popAndPaste,
    reverseStack,
    moveStackItem,
    removeStackItem,
    clearStack,
  }
})
