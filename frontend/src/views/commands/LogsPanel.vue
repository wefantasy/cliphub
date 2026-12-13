<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, History, RefreshCw, Trash2 } from 'lucide-vue-next'
import type { ExecutionStatus } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useUiStore } from '@/stores/ui'
import { formatDateTime, formatDuration, formatRelative } from '@/utils/format'
import Segmented from '@/components/ui/Segmented.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import Spinner from '@/components/ui/Spinner.vue'
import { STATUS_BADGE, TRIGGER_ICONS } from './commandMeta'

/** Execution log list (CommandService.ListExecutionLogs) with live prepend from command:executed. */
const { t } = useI18n()
const store = useCommandsStore()
const ui = useUiStore()

type StatusFilter = 'all' | ExecutionStatus
const statusFilter = ref<StatusFilter>('all')
const expanded = ref<Set<string>>(new Set())

const filterOptions = computed(() =>
  (['all', 'success', 'error', 'timeout', 'cancelled'] as StatusFilter[]).map((s) => ({
    value: s,
    label: s === 'all' ? t('commands.logs.all') : t('commands.status.' + s),
  })),
)
const rows = computed(() => (statusFilter.value === 'all' ? store.logs : store.logs.filter((l) => l.status === statusFilter.value)))

function toggle(id: string) {
  const next = new Set(expanded.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expanded.value = next
}

async function clear() {
  const ok = await ui.confirm({
    title: t('commands.logs.clearTitle'),
    message: t('common.confirm.irreversible'),
    confirmText: t('common.actions.clear'),
    danger: true,
  })
  if (ok) await store.clearLogs()
}

onMounted(() => store.loadLogs())
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <div class="flex shrink-0 flex-wrap items-center gap-2 border-b border-line px-4 py-2">
      <Segmented v-model="statusFilter" size="sm" :options="filterOptions" />
      <span class="ml-auto text-xs text-subtle">{{ t('commands.logs.count', { n: rows.length }) }}</span>
      <button class="btn btn-sm btn-ghost btn-icon" :title="t('common.actions.refresh')" :disabled="store.logsLoading" @click="store.loadLogs()">
        <RefreshCw class="size-3.5" :class="store.logsLoading ? 'animate-spin' : ''" />
      </button>
      <button class="btn btn-sm" :disabled="!store.logs.length" @click="clear">
        <Trash2 class="size-3.5" />{{ t('commands.logs.clear') }}
      </button>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto">
      <div v-if="store.logsLoading && !store.logsLoaded" class="flex justify-center py-10"><Spinner /></div>
      <EmptyState
        v-else-if="!rows.length"
        :icon="History"
        :title="store.logs.length ? t('commands.logs.noMatch') : t('commands.logs.empty')"
        :description="store.logs.length ? undefined : t('commands.logs.emptyHint')"
      />
      <ul v-else class="divide-y divide-line">
        <li v-for="log in rows" :key="log.id">
          <button
            type="button"
            class="flex w-full items-center gap-2.5 px-4 py-2 text-left hover:bg-hover compact:py-1"
            :aria-expanded="expanded.has(log.id)"
            @click="toggle(log.id)"
          >
            <ChevronRight class="size-3.5 shrink-0 text-subtle transition-transform" :class="expanded.has(log.id) ? 'rotate-90' : ''" />
            <span class="w-24 shrink-0 truncate text-xs text-muted" :title="formatDateTime(log.createdAt)">{{ formatRelative(log.createdAt) }}</span>
            <span class="min-w-0 flex-1 truncate text-[0.8125rem] font-medium">{{ log.commandName }}</span>
            <span class="badge shrink-0">
              <component :is="TRIGGER_ICONS[log.triggerType] ?? TRIGGER_ICONS.manual" class="size-3" />
              {{ t('commands.triggers.type.' + log.triggerType) }}
            </span>
            <span class="badge shrink-0" :class="STATUS_BADGE[log.status]">{{ t('commands.status.' + log.status) }}</span>
            <span class="w-14 shrink-0 text-right text-xs text-subtle">{{ formatDuration(log.durationMs) }}</span>
          </button>
          <div v-if="expanded.has(log.id)" class="space-y-2 bg-surface/60 px-4 pb-3 pl-10 pt-1 text-xs">
            <div v-if="log.error">
              <div class="panel-title mb-0.5">{{ t('commands.result.error') }}</div>
              <pre class="code selectable whitespace-pre-wrap break-words rounded-md bg-danger-soft px-2.5 py-1.5 text-danger">{{ log.error }}</pre>
            </div>
            <div>
              <div class="panel-title mb-0.5">{{ t('commands.logs.input') }}</div>
              <pre
                v-if="log.inputPreview"
                class="code selectable max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-surface px-2.5 py-1.5"
              >{{ log.inputPreview }}</pre>
              <p v-else class="text-subtle">—</p>
            </div>
            <div>
              <div class="panel-title mb-0.5">{{ t('commands.result.output') }}</div>
              <pre
                v-if="log.outputPreview"
                class="code selectable max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-surface px-2.5 py-1.5"
              >{{ log.outputPreview }}</pre>
              <p v-else class="text-subtle">—</p>
            </div>
            <p class="text-subtle">
              {{ formatDateTime(log.createdAt) }}
              <template v-if="log.exitCode"> · {{ t('commands.result.exitCode', { code: log.exitCode }) }}</template>
            </p>
          </div>
        </li>
      </ul>
    </div>
  </div>
</template>
