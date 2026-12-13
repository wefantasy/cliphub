import { useI18n } from 'vue-i18n'
import { clipboardApi, errorMessage, type ClipboardItem } from '@/api'
import { useHistoryStore } from '@/stores/history'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'

/** Item actions shared by rows, the context menu, the detail pane and keyboard shortcuts. */
export function useClipActions() {
  const { t } = useI18n()
  const history = useHistoryStore()
  const settings = useSettingsStore()
  const ui = useUiStore()

  /** Pastes into the previously focused app (hiding window according to HideAfterAction). */
  async function paste(item: ClipboardItem, plainOnly = false) {
    try {
      await clipboardApi.paste(item.id, plainOnly)
      history.markUsed(item.id)
      // Show copied feedback when staying visible in copy-only mode (avoid queuing a toast on a hidden window).
      if (settings.settings?.paste.defaultBehavior === 'copy_only' && !(settings.settings?.paste.hideAfterAction ?? true)) {
        ui.success(t('common.state.copied'))
      }
    } catch (e) {
      ui.error(errorMessage(e))
    }
  }

  async function copy(item: ClipboardItem, plainOnly = false) {
    try {
      await clipboardApi.copy(item.id, plainOnly)
      history.markUsed(item.id)
      ui.success(t('common.state.copied'))
    } catch (e) {
      ui.error(errorMessage(e))
    }
  }

  const togglePinned = (item: ClipboardItem) => history.setPinned(item, !item.pinned)
  const toggleFavorite = (item: ClipboardItem) => history.setFavorite(item, !item.favorite)
  const remove = (item: ClipboardItem) => history.remove(item.id)

  async function addToStack(ids: string[]) {
    const size = await history.enqueue(ids)
    if (size >= 0) ui.success(t('history.stack.added', { n: size }))
  }

  async function mergeAndPaste(ids: string[], separator: string) {
    try {
      await clipboardApi.mergeAndPaste(ids, separator)
      ids.forEach((id) => history.markUsed(id))
      history.clearSelection()
    } catch (e) {
      ui.error(errorMessage(e))
    }
  }

  async function removeSelected() {
    const ids = history.selectedItems.map((i) => i.id)
    if (!ids.length) return
    const ok = await ui.confirm({
      title: t('history.selection.deleteTitle', { n: ids.length }, ids.length),
      message: t('common.confirm.irreversible'),
      confirmText: t('common.actions.delete'),
      danger: true,
    })
    if (!ok) return
    const deleted = await history.removeMany(ids)
    if (deleted > 0) ui.success(t('history.selection.deleted', { n: deleted }, deleted))
  }

  return { paste, copy, togglePinned, toggleFavorite, remove, addToStack, mergeAndPaste, removeSelected }
}
