<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, Trash2, Database, AppWindow } from 'lucide-vue-next'
import { clipboardApi, errorMessage, onBackendEvent, CONTENT_KINDS, CONTENT_TYPES, type ClipboardStats } from '@/api'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import { formatBytes, formatNumber } from '@/utils/format'
import Spinner from '@/components/ui/Spinner.vue'
import ClearHistoryDialog from './ClearHistoryDialog.vue'

/** `active` = settings view is visible; stats only refresh from backend events while active. */
const props = defineProps<{ active: boolean }>()
const { t } = useI18n()
const ui = useUiStore()
const settingsStore = useSettingsStore()

const stats = ref<ClipboardStats | null>(null)
const loading = ref(false)
const clearOpen = ref(false)
const clearing = ref(false)

async function refresh() {
  if (loading.value) return
  loading.value = true
  try {
    stats.value = await clipboardApi.stats()
  } catch (e) {
    ui.error(errorMessage(e))
  } finally {
    loading.value = false
  }
}

let debounceTimer: ReturnType<typeof setTimeout> | undefined
function scheduleRefresh() {
  if (!props.active) return
  clearTimeout(debounceTimer)
  debounceTimer = setTimeout(refresh, 600)
}
onBackendEvent('clipboard:captured', scheduleRefresh)
onBackendEvent('clipboard:cleared', scheduleRefresh)
onBeforeUnmount(() => clearTimeout(debounceTimer))

watch(
  () => props.active,
  (active) => {
    if (active) refresh()
    else clearTimeout(debounceTimer)
  },
  { immediate: true },
)

const summary = computed(() => [
  { key: 'totalItems', value: formatNumber(stats.value?.totalItems) },
  { key: 'pinned', value: formatNumber(stats.value?.pinnedCount) },
  { key: 'favorites', value: formatNumber(stats.value?.favoriteCount) },
  { key: 'totalSize', value: formatBytes(stats.value?.totalBytes) },
])

function breakdown<K extends string>(keys: K[], counts: Partial<Record<K, number>> | undefined, labelPrefix: string) {
  const rows = keys
    .map((k) => ({ key: k, label: t(`${labelPrefix}.${k}`), count: counts?.[k] ?? 0 }))
    .filter((r) => r.count > 0)
    .sort((a, b) => b.count - a.count)
  const max = Math.max(1, ...rows.map((r) => r.count))
  return rows.map((r) => ({ ...r, pct: (r.count / max) * 100 }))
}

const byType = computed(() => breakdown(CONTENT_TYPES, stats.value?.byContentType, 'common.contentType'))
const byKind = computed(() => breakdown(CONTENT_KINDS, stats.value?.byContentKind, 'common.contentKind'))
const topApps = computed(() => {
  const apps = stats.value?.topSourceApps ?? []
  const max = Math.max(1, ...apps.map((a) => a.count))
  return apps.map((a) => ({ ...a, label: a.appName || a.app || t('common.state.unknown'), pct: (a.count / max) * 100 }))
})

async function clearHistory(keepPinned: boolean, keepFavorites: boolean) {
  clearing.value = true
  try {
    await clipboardApi.clearHistory(keepPinned, keepFavorites)
    clearOpen.value = false
    ui.success(t('settings.storage.cleared'))
    await refresh()
  } catch (e) {
    ui.error(errorMessage(e))
  } finally {
    clearing.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <section class="space-y-2">
      <div class="flex items-end gap-2 px-1">
        <h3 class="panel-title flex-1">{{ t('settings.storage.overviewTitle') }}</h3>
        <Spinner v-if="loading" />
        <button type="button" class="btn btn-ghost btn-sm" :disabled="loading" @click="refresh">
          <RefreshCw class="size-3.5" />
          {{ t('common.actions.refresh') }}
        </button>
      </div>
      <div class="grid grid-cols-2 gap-2 lg:grid-cols-4">
        <div v-for="s in summary" :key="s.key" class="card px-4 py-3">
          <div class="text-xs text-muted">{{ t(`settings.storage.${s.key}`) }}</div>
          <div class="mt-1 text-lg font-semibold tabular-nums">{{ stats ? s.value : '—' }}</div>
        </div>
      </div>
    </section>

    <div class="grid gap-4 lg:grid-cols-2">
      <section class="card space-y-2.5 px-4 py-3">
        <h3 class="panel-title">{{ t('settings.storage.byType') }}</h3>
        <p v-if="!byType.length" class="hint">{{ t('settings.storage.noData') }}</p>
        <div v-for="r in byType" :key="r.key" class="space-y-1">
          <div class="flex items-center justify-between text-xs">
            <span class="text-fg">{{ r.label }}</span>
            <span class="tabular-nums text-muted">{{ formatNumber(r.count) }}</span>
          </div>
          <div class="h-1.5 overflow-hidden rounded-full bg-hover">
            <div class="h-full rounded-full bg-accent" :style="{ width: `${r.pct}%` }" />
          </div>
        </div>
      </section>
      <section class="card space-y-2.5 px-4 py-3">
        <h3 class="panel-title">{{ t('settings.storage.byKind') }}</h3>
        <p v-if="!byKind.length" class="hint">{{ t('settings.storage.noData') }}</p>
        <div v-for="r in byKind" :key="r.key" class="space-y-1">
          <div class="flex items-center justify-between text-xs">
            <span class="text-fg">{{ r.label }}</span>
            <span class="tabular-nums text-muted">{{ formatNumber(r.count) }}</span>
          </div>
          <div class="h-1.5 overflow-hidden rounded-full bg-hover">
            <div class="h-full rounded-full bg-info" :style="{ width: `${r.pct}%` }" />
          </div>
        </div>
      </section>
    </div>

    <section class="card space-y-2.5 px-4 py-3">
      <h3 class="panel-title">{{ t('settings.storage.topApps') }}</h3>
      <p v-if="!topApps.length" class="hint">{{ t('settings.storage.noData') }}</p>
      <div v-for="a in topApps" :key="a.app + a.appName" class="flex items-center gap-3">
        <AppWindow class="size-3.5 shrink-0 text-subtle" />
        <div class="min-w-0 flex-1 space-y-1">
          <div class="flex items-center justify-between gap-2 text-xs">
            <span class="truncate text-fg" :title="a.app">{{ a.label }}</span>
            <span class="shrink-0 tabular-nums text-muted">{{ formatNumber(a.count) }}</span>
          </div>
          <div class="h-1.5 overflow-hidden rounded-full bg-hover">
            <div class="h-full rounded-full bg-success" :style="{ width: `${a.pct}%` }" />
          </div>
        </div>
      </div>
    </section>

    <section class="space-y-2">
      <h3 class="panel-title px-1 text-danger">{{ t('settings.storage.dangerTitle') }}</h3>
      <div class="card flex items-center gap-4 border-danger/40 px-4 py-3">
        <Database class="size-4 shrink-0 text-danger" />
        <div class="min-w-0 flex-1">
          <div class="text-[0.8125rem] font-medium">{{ t('settings.storage.clearHistory') }}</div>
          <p class="hint mt-0.5">{{ t('settings.storage.clearHistoryHint') }}</p>
        </div>
        <button type="button" class="btn btn-danger btn-sm" :disabled="clearing" @click="clearOpen = true">
          <Trash2 class="size-3.5" />
          {{ t('settings.storage.clearHistory') }}
        </button>
      </div>
    </section>

    <ClearHistoryDialog
      v-model:open="clearOpen"
      :busy="clearing"
      :default-keep-pinned="settingsStore.settings?.retention.keepPinned ?? true"
      :default-keep-favorites="settingsStore.settings?.retention.keepFavorites ?? true"
      @confirm="clearHistory"
    />
  </div>
</template>
