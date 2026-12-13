<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ExecutionResult } from '@/api'
import { formatDuration } from '@/utils/format'
import { STATUS_BADGE } from './commandMeta'

/** Renders an ExecutionResult: status, output, error, exit code, duration, resolved variables. */
const props = defineProps<{ result: ExecutionResult }>()
const { t } = useI18n()
const variables = computed(() => Object.entries(props.result.variables ?? {}).sort(([a], [b]) => a.localeCompare(b)))
</script>

<template>
  <div class="flex flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2 text-xs">
      <span class="badge" :class="STATUS_BADGE[result.status]">{{ t('commands.status.' + result.status) }}</span>
      <span class="text-muted">{{ formatDuration(result.durationMs) }}</span>
      <span v-if="result.exitCode" class="text-muted">{{ t('commands.result.exitCode', { code: result.exitCode }) }}</span>
    </div>
    <pre
      v-if="result.error"
      class="code selectable max-h-40 overflow-auto whitespace-pre-wrap break-words rounded-md bg-danger-soft px-3 py-2 text-danger"
    >{{ result.error }}</pre>
    <div>
      <div class="panel-title mb-1">{{ t('commands.result.output') }}</div>
      <pre
        v-if="result.output"
        class="code selectable max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-surface px-3 py-2"
      >{{ result.output }}</pre>
      <p v-else class="text-xs text-subtle">{{ t('commands.result.noOutput') }}</p>
    </div>
    <div v-if="variables.length">
      <div class="panel-title mb-1">{{ t('commands.result.variables') }}</div>
      <div class="overflow-hidden rounded-md border border-line">
        <table class="w-full text-left text-xs">
          <tbody>
          <tr v-for="[k, v] in variables" :key="k" class="border-t border-line first:border-t-0">
            <td class="selectable w-1/3 px-2 py-1 align-top font-mono text-accent">{{ k }}</td>
            <td class="selectable whitespace-pre-wrap break-all px-2 py-1 font-mono">{{ v }}</td>
          </tr>
          </tbody>
        </table>
      </div>
    </div>
  </div>
</template>
