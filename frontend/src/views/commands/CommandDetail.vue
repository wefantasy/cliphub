<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Pencil, Pin, PinOff, Play, Trash2, TriangleAlert } from 'lucide-vue-next'
import { commandApi, type Command, type FormField } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useUiStore } from '@/stores/ui'
import { formatDateTime, formatNumber, formatRelative } from '@/utils/format'
import { modKey } from '@/utils/hotkey'
import Toggle from '@/components/ui/Toggle.vue'
import CommandIcon from './CommandIcon.vue'
import TriggerSummary from './TriggerSummary.vue'

const props = defineProps<{ cmd: Command }>()
const emit = defineEmits<{ run: []; edit: []; duplicate: [] }>()
const { t } = useI18n()
const store = useCommandsStore()
const ui = useUiStore()

const folder = computed(() => (props.cmd.folderId ? store.folderById.get(props.cmd.folderId) : undefined))
const outputMode = computed(() => props.cmd.outputMode || 'none')
const headers = computed(() => Object.entries(props.cmd.actionHeaders ?? {}))
const running = computed(() => store.running.has(props.cmd.id))

// Fields the Run button will prompt for (explicit + {{input:…}} placeholders).
const inputs = ref<FormField[]>([])
watch(
  () => props.cmd,
  async (cmd) => {
    try {
      const fields = await commandApi.extractFormFields(cmd)
      if (cmd === props.cmd) inputs.value = fields
    } catch {
      inputs.value = []
    }
  },
  { immediate: true },
)

async function remove() {
  const ok = await ui.confirm({
    title: t('common.confirm.deleteTitle', { name: props.cmd.name }),
    message: t('common.confirm.irreversible'),
    confirmText: t('common.actions.delete'),
    danger: true,
  })
  if (ok) await store.removeCommand(props.cmd.id)
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- Header -->
    <div class="shrink-0 border-b border-line px-5 py-4">
      <div class="flex items-start gap-3">
        <span class="flex size-10 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-lg text-accent">
          <CommandIcon :icon="cmd.icon" :kind="cmd.kind" />
        </span>
        <div class="min-w-0 flex-1">
          <h2 class="selectable truncate text-base font-semibold" :title="cmd.name">{{ cmd.name }}</h2>
          <div class="mt-1 flex flex-wrap items-center gap-1.5">
            <span class="badge badge-accent">{{ t('commands.kind.' + cmd.kind) }}</span>
            <span v-if="folder" class="badge">
              <span v-if="folder.color" class="size-1.5 rounded-full" :style="{ backgroundColor: folder.color }" />
              {{ folder.name }}
            </span>
            <span v-if="cmd.pinned" class="badge"><Pin class="size-3" />{{ t('commands.detail.pinned') }}</span>
            <span v-if="!cmd.enabled" class="badge badge-warning">{{ t('common.state.disabled') }}</span>
          </div>
        </div>
      </div>
      <p v-if="cmd.description" class="selectable mt-2 text-[0.8125rem] text-muted">{{ cmd.description }}</p>

      <div class="mt-3 flex flex-wrap items-center gap-1.5">
        <button class="btn btn-primary btn-sm" :disabled="running" :title="`${t('common.actions.run')} (↩)`" @click="emit('run')">
          <Play class="size-3.5" :class="running ? 'animate-pulse' : ''" />
          {{ t('common.actions.run') }}
        </button>
        <button class="btn btn-sm" :title="`${t('common.actions.edit')} (${modKey()}E)`" @click="emit('edit')">
          <Pencil class="size-3.5" />{{ t('common.actions.edit') }}
        </button>
        <button class="btn btn-sm btn-icon" :title="t('commands.detail.duplicate')" @click="emit('duplicate')">
          <Copy class="size-3.5" />
        </button>
        <button
          class="btn btn-sm btn-icon"
          :title="cmd.pinned ? t('commands.detail.unpin') : t('commands.detail.pin')"
          @click="store.patchCommand(cmd, { pinned: !cmd.pinned })"
        >
          <PinOff v-if="cmd.pinned" class="size-3.5" />
          <Pin v-else class="size-3.5" />
        </button>
        <button class="btn btn-sm btn-icon text-danger" :title="t('common.actions.delete')" @click="remove">
          <Trash2 class="size-3.5" />
        </button>
        <label class="ml-auto flex items-center gap-2 text-xs text-muted">
          {{ cmd.enabled ? t('common.state.enabled') : t('common.state.disabled') }}
          <Toggle
            :model-value="cmd.enabled"
            size="sm"
            :label="t('commands.editor.enabled')"
            @update:model-value="store.patchCommand(cmd, { enabled: $event })"
          />
        </label>
      </div>
      <p v-if="!cmd.enabled" class="mt-2 flex items-start gap-1.5 rounded-md bg-warning-soft px-2.5 py-1.5 text-xs text-warning">
        <TriangleAlert class="mt-px size-3.5 shrink-0" />
        {{ t('commands.detail.disabledWarning') }}
      </p>
    </div>

    <!-- Body -->
    <div class="min-h-0 flex-1 space-y-4 overflow-y-auto px-5 py-4">
      <section>
        <h3 class="panel-title mb-1.5">{{ t('commands.detail.content') }}</h3>
        <template v-if="cmd.kind === 'script'">
          <div class="mb-1.5 flex flex-wrap gap-1.5">
            <span class="badge">{{ t('commands.scriptLang.' + (cmd.scriptLang || 'shell')) }}</span>
            <span v-if="cmd.scriptLang === 'javascript'" class="badge">
              {{ t('commands.runtime.' + (cmd.runtimeMode || 'embedded')) }}
            </span>
            <span v-if="cmd.workingDir" class="badge font-mono" :title="t('commands.editor.workingDir')">{{ cmd.workingDir }}</span>
            <span v-if="cmd.timeoutSeconds" class="badge">{{ t('commands.detail.timeout', { n: cmd.timeoutSeconds }) }}</span>
          </div>
        </template>
        <template v-if="cmd.kind === 'action'">
          <div class="mb-1.5 flex flex-wrap items-center gap-1.5">
            <span class="badge">{{ t('commands.actionKind.' + (cmd.actionKind || 'open_url')) }}</span>
            <span v-if="cmd.actionKind === 'http'" class="badge badge-info font-mono">{{ cmd.actionMethod || 'GET' }}</span>
          </div>
          <pre class="code selectable overflow-x-auto whitespace-pre-wrap break-all rounded-md border border-line bg-surface px-3 py-2">{{ cmd.actionTarget }}</pre>
          <div v-if="cmd.actionKind === 'http' && headers.length" class="mt-2 rounded-md border border-line bg-surface px-3 py-2 text-xs">
            <div v-for="[k, v] in headers" :key="k" class="selectable font-mono">
              <span class="text-muted">{{ k }}:</span> {{ v }}
            </div>
          </div>
          <pre
            v-if="cmd.actionKind === 'http' && cmd.actionBody"
            class="code selectable mt-2 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-line bg-surface px-3 py-2"
          >{{ cmd.actionBody }}</pre>
        </template>
        <pre
          v-else
          class="selectable max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md border border-line bg-surface px-3 py-2"
          :class="cmd.kind === 'script' ? 'code' : 'content-text font-mono'"
        >{{ cmd.content || '—' }}</pre>
      </section>

      <section>
        <h3 class="panel-title mb-1.5">{{ t('commands.output.label') }}</h3>
        <p class="text-[0.8125rem]">
          <span class="font-medium">{{ t('commands.output.' + outputMode + '.label') }}</span>
          <span class="text-muted"> — {{ t('commands.output.' + outputMode + '.description') }}</span>
        </p>
      </section>

      <section v-if="inputs.length">
        <h3 class="panel-title mb-1.5">{{ t('commands.detail.inputs') }}</h3>
        <div class="flex flex-wrap gap-1.5">
          <span v-for="f in inputs" :key="f.name" class="badge" :title="f.name">
            {{ f.label || f.name }}
            <span class="text-subtle">· {{ t('commands.fieldType.' + f.type) }}</span>
            <span v-if="f.required" class="text-danger">*</span>
          </span>
        </div>
      </section>

      <section>
        <h3 class="panel-title mb-1.5">{{ t('commands.triggers.title') }}</h3>
        <p v-if="!cmd.triggers?.length" class="text-xs text-subtle">{{ t('commands.detail.noTriggers') }}</p>
        <ul v-else class="space-y-1.5">
          <li v-for="tr in cmd.triggers" :key="tr.id">
            <TriggerSummary :rule="tr" />
          </li>
        </ul>
      </section>

      <section v-if="cmd.tags?.length">
        <h3 class="panel-title mb-1.5">{{ t('commands.editor.tags') }}</h3>
        <div class="flex flex-wrap gap-1">
          <span v-for="tag in cmd.tags" :key="tag" class="badge">#{{ tag }}</span>
        </div>
      </section>

      <section class="grid grid-cols-2 gap-x-4 gap-y-1 text-xs">
        <span class="text-subtle">{{ t('commands.detail.useCount') }}</span>
        <span>{{ formatNumber(cmd.useCount) }}</span>
        <span class="text-subtle">{{ t('commands.detail.lastUsed') }}</span>
        <span :title="formatDateTime(cmd.lastUsedAt)">{{ cmd.lastUsedAt ? formatRelative(cmd.lastUsedAt) : t('commands.detail.never') }}</span>
        <span class="text-subtle">{{ t('commands.detail.created') }}</span>
        <span>{{ formatDateTime(cmd.createdAt) }}</span>
        <span class="text-subtle">{{ t('commands.detail.updated') }}</span>
        <span>{{ formatDateTime(cmd.updatedAt) }}</span>
      </section>
    </div>
  </div>
</template>
