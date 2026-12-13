<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { TriangleAlert } from 'lucide-vue-next'
import { COMMAND_KINDS, OUTPUT_MODES, commandApi, errorMessage, type Command, type CommandKind, type FormField } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import { isModPressed, modKey } from '@/utils/hotkey'
import Modal from '@/components/ui/Modal.vue'
import Segmented from '@/components/ui/Segmented.vue'
import Select from '@/components/ui/Select.vue'
import Toggle from '@/components/ui/Toggle.vue'
import TagInput from '@/components/ui/TagInput.vue'
import CommandIcon from './CommandIcon.vue'
import EditorContent from './EditorContent.vue'
import IconPicker from './IconPicker.vue'
import FieldsEditor from './FieldsEditor.vue'
import TriggersEditor from './TriggersEditor.vue'
import TestPanel from './TestPanel.vue'
import {
  KIND_ICONS,
  applyKindDefaults,
  defaultOutputMode,
  headersToRows,
  rowsToHeaders,
  toSavePayload,
  type HeaderRow,
} from './commandMeta'
import { validateDraft, type EditorTab } from './editorValidation'

/** Full command editor in a modal. Open with `open(draft)`; draft.id === '' creates. */
const emit = defineEmits<{ saved: [cmd: Command] }>()
const { t } = useI18n()
const store = useCommandsStore()
const settings = useSettingsStore()
const ui = useUiStore()

const visible = ref(false)
const draft = ref<Command | null>(null)
const headerRows = ref<HeaderRow[]>([])
const tab = ref<EditorTab>('general')
const snapshot = ref('')
const showErrors = ref(false)
const saving = ref(false)
const confirmingDiscard = ref(false)

const TABS: EditorTab[] = ['general', 'content', 'inputs', 'triggers', 'test']

function open(cmd: Command, initialTab: EditorTab = 'general') {
  applyKindDefaults(cmd, settings.platform.os)
  draft.value = cmd
  headerRows.value = headersToRows(cmd.actionHeaders)
  tab.value = initialTab
  showErrors.value = false
  confirmingDiscard.value = false
  detected.value = []
  snapshot.value = serialize()
  visible.value = true
  refreshDetected(true)
}
defineExpose({ open })

const serialize = () => JSON.stringify({ d: draft.value, h: headerRows.value })
const dirty = computed(() => visible.value && serialize() !== snapshot.value)
const isNew = computed(() => !draft.value?.id)

/** Normalized command as it would be saved (also used for Test and field detection). */
const payload = computed<Command | null>(() =>
  draft.value ? toSavePayload({ ...draft.value, actionHeaders: rowsToHeaders(headerRows.value) }) : null,
)

const issues = computed(() => (draft.value ? validateDraft(draft.value) : {}))
/** Errors are only shown after a save attempt; warnings always. */
const shownIssues = computed(() =>
  Object.fromEntries(Object.entries(issues.value).filter(([, i]) => i.level === 'warning' || showErrors.value)),
)
const errorCount = computed(() => Object.values(issues.value).filter((i) => i.level === 'error').length)
function tabHasIssue(tb: EditorTab): 'error' | 'warning' | undefined {
  const levels = Object.values(shownIssues.value).filter((i) => i.tab === tb).map((i) => i.level)
  return levels.includes('error') ? 'error' : levels[0]
}

// ----- live "detected fields" (debounced CommandService.ExtractFormFields) -----
const detected = ref<FormField[]>([])
const detecting = ref(false)
let detectTimer: ReturnType<typeof setTimeout> | undefined
let detectSeq = 0
async function refreshDetected(immediate = false) {
  clearTimeout(detectTimer)
  const runIt = async () => {
    const p = payload.value
    if (!p) return
    const seq = ++detectSeq
    detecting.value = true
    try {
      const fields = await commandApi.extractFormFields(p)
      if (seq === detectSeq) detected.value = fields
    } catch {
      /* keep the previous preview */
    } finally {
      if (seq === detectSeq) detecting.value = false
    }
  }
  if (immediate) runIt()
  else detectTimer = setTimeout(runIt, 400)
}
watch(
  () =>
    payload.value &&
    JSON.stringify([payload.value.fields, payload.value.content, payload.value.actionTarget, payload.value.actionBody, payload.value.actionHeaders]),
  () => {
    if (visible.value) refreshDetected()
  },
)
onBeforeUnmount(() => clearTimeout(detectTimer))

// ----- open / close -----
const modalOpen = computed({
  get: () => visible.value,
  set: (v: boolean) => {
    if (!v) requestClose()
  },
})

function requestClose() {
  if (dirty.value && !confirmingDiscard.value) {
    // Inline confirmation: the global ConfirmDialog may stack below this modal.
    confirmingDiscard.value = true
    return
  }
  if (!confirmingDiscard.value || !dirty.value) close()
}
function close() {
  visible.value = false
  confirmingDiscard.value = false
}

async function save() {
  const d = draft.value
  if (!d || saving.value) return
  showErrors.value = true
  if (errorCount.value) {
    const first = Object.values(issues.value).find((i) => i.level === 'error')
    if (first) tab.value = first.tab
    return
  }
  saving.value = true
  try {
    const saved = await store.saveCommand({ ...d, actionHeaders: rowsToHeaders(headerRows.value) })
    ui.success(t('commands.editor.savedToast', { name: saved.name }))
    close()
    emit('saved', saved)
  } catch (e) {
    ui.error(errorMessage(e))
  } finally {
    saving.value = false
  }
}

const testPanel = ref<InstanceType<typeof TestPanel> | null>(null)
function onKeydown(e: KeyboardEvent) {
  if (!isModPressed(e) || e.altKey || e.shiftKey) return
  if (e.key.toLowerCase() === 's') {
    e.preventDefault()
    save()
  } else if (e.key === 'Enter' && tab.value === 'test') {
    e.preventDefault()
    testPanel.value?.run()
  }
}

const kindOptions = computed(() => COMMAND_KINDS.map((k) => ({ value: k, label: t('commands.kind.' + k), icon: KIND_ICONS[k] })))
const kindModel = computed({
  get: () => draft.value?.kind ?? 'snippet',
  set: (kind: CommandKind) => {
    const d = draft.value
    if (!d || d.kind === kind) return
    // Carry the output mode along when it was still the previous kind's default.
    if (!d.outputMode || d.outputMode === defaultOutputMode(d.kind)) d.outputMode = defaultOutputMode(kind)
    d.kind = kind
    applyKindDefaults(d, settings.platform.os)
  },
})
const outputModel = computed({
  get: () => draft.value?.outputMode || 'none',
  set: (m: string) => {
    if (draft.value) draft.value.outputMode = m as Command['outputMode']
  },
})
const folderModel = computed({
  get: () => draft.value?.folderId ?? '',
  set: (v: string) => {
    if (draft.value) draft.value.folderId = v
  },
})
const folderOptions = computed(() => [
  { value: '', label: t('commands.folders.uncategorized') },
  ...store.folders.map((f) => ({ value: f.id, label: f.name })),
])
const outputOptions = computed(() =>
  OUTPUT_MODES.map((m) => ({ value: m, label: t('commands.output.' + m + '.label') })),
)
const title = computed(() =>
  isNew.value ? t('commands.editor.newTitle', { kind: t('commands.kind.' + (draft.value?.kind ?? 'snippet')) }) : t('commands.editor.editTitle'),
)
</script>

<template>
  <Modal v-model:open="modalOpen" size="full" flush @keydown="onKeydown">
    <template #header>
      <h2 class="flex min-w-0 flex-1 items-center gap-2 text-sm font-semibold">
        <CommandIcon v-if="draft" :icon="draft.icon" :kind="draft.kind" class="text-accent" />
        <span class="truncate">{{ title }}</span>
        <span v-if="draft && !isNew" class="truncate font-normal text-muted">— {{ draft.name }}</span>
        <span v-if="dirty" class="size-1.5 shrink-0 rounded-full bg-accent" :title="t('common.state.unsavedChanges')" />
      </h2>
    </template>

    <div v-if="draft" class="flex h-full min-h-0 flex-col" @keydown="onKeydown">
      <!-- Tabs -->
      <div class="flex shrink-0 gap-1 overflow-x-auto border-b border-line px-3">
        <button
          v-for="tb in TABS"
          :key="tb"
          type="button"
          class="relative -mb-px flex items-center gap-1.5 whitespace-nowrap border-b-2 px-2.5 py-2 text-[0.8125rem] font-medium"
          :class="tab === tb ? 'border-accent text-accent' : 'border-transparent text-muted hover:text-fg'"
          @click="tab = tb"
        >
          {{ t('commands.editor.tabs.' + (tb === 'content' ? draft.kind : tb)) }}
          <span
            v-if="tabHasIssue(tb)"
            class="size-1.5 rounded-full"
            :class="tabHasIssue(tb) === 'error' ? 'bg-danger' : 'bg-warning'"
          />
          <span v-if="tb === 'inputs' && detected.length" class="badge h-4 px-1 text-[0.625rem]">{{ detected.length }}</span>
          <span v-if="tb === 'triggers' && draft.triggers?.length" class="badge h-4 px-1 text-[0.625rem]">{{ draft.triggers.length }}</span>
        </button>
      </div>

      <div class="min-h-0 flex-1 overflow-y-auto p-4">
        <!-- General -->
        <div v-show="tab === 'general'" class="grid grid-cols-1 gap-3 md:grid-cols-2">
          <div>
            <label class="label" for="cmd-name">{{ t('commands.editor.name') }} <span class="text-danger">*</span></label>
            <input
              id="cmd-name"
              v-model="draft.name"
              class="input"
              :class="shownIssues.name ? 'border-danger' : ''"
              :placeholder="t('commands.editor.namePlaceholder')"
              autofocus
            />
            <p v-if="shownIssues.name" class="mt-1 text-xs text-danger">{{ t(shownIssues.name.message) }}</p>
          </div>
          <div>
            <label class="label" for="cmd-icon">{{ t('commands.editor.icon') }}</label>
            <IconPicker id="cmd-icon" v-model="draft.icon" :kind="draft.kind" />
            <p class="hint mt-1">{{ t('commands.iconHint') }}</p>
          </div>
          <div class="md:col-span-2">
            <label class="label" for="cmd-desc">{{ t('commands.editor.description') }}</label>
            <input id="cmd-desc" v-model="draft.description" class="input" :placeholder="t('commands.editor.descriptionPlaceholder')" />
          </div>
          <div class="md:col-span-2">
            <span class="label">{{ t('commands.editor.kind') }}</span>
            <Segmented v-model="kindModel" :options="kindOptions" />
            <p class="hint mt-1">{{ t('commands.kindHint.' + draft.kind) }}</p>
          </div>
          <div>
            <label class="label" for="cmd-folder">{{ t('commands.editor.folder') }}</label>
            <Select id="cmd-folder" v-model="folderModel" :options="folderOptions" />
          </div>
          <div>
            <label class="label" for="cmd-output">{{ t('commands.output.label') }}</label>
            <Select id="cmd-output" v-model="outputModel" :options="outputOptions" />
            <p class="hint mt-1">{{ t('commands.output.' + outputModel + '.description') }}</p>
          </div>
          <div class="md:col-span-2">
            <span class="label">{{ t('commands.editor.tags') }}</span>
            <TagInput v-model="draft.tags" :placeholder="t('commands.editor.tagsPlaceholder')" />
          </div>
          <div class="flex flex-wrap items-center gap-6 md:col-span-2">
            <label class="flex items-center gap-2 text-[0.8125rem]">
              <Toggle v-model="draft.enabled" />{{ t('commands.editor.enabled') }}
            </label>
            <label class="flex items-center gap-2 text-[0.8125rem]">
              <Toggle v-model="draft.pinned" />{{ t('commands.editor.pinned') }}
            </label>
          </div>
          <p class="hint md:col-span-2">{{ t('commands.editor.enabledHint') }}</p>
        </div>

        <EditorContent
          v-if="tab === 'content'"
          v-model:header-rows="headerRows"
          :draft="draft"
          :issues="shownIssues"
          :os="settings.platform.os"
        />
        <FieldsEditor v-if="tab === 'inputs'" :draft="draft" :detected="detected" :detecting="detecting" :issues="shownIssues" />
        <TriggersEditor v-if="tab === 'triggers'" :draft="draft" :issues="shownIssues" />
        <TestPanel v-if="payload" v-show="tab === 'test'" ref="testPanel" :payload="payload" :fields="detected" />
      </div>
    </div>

    <template #footer>
      <template v-if="confirmingDiscard">
        <span class="mr-auto flex items-center gap-1.5 text-xs text-warning">
          <TriangleAlert class="size-3.5" />{{ t('commands.editor.discardPrompt') }}
        </span>
        <button class="btn" @click="confirmingDiscard = false">{{ t('commands.editor.keepEditing') }}</button>
        <button class="btn btn-danger" @click="close">{{ t('common.actions.discard') }}</button>
      </template>
      <template v-else>
        <span class="mr-auto truncate text-xs text-subtle">
          <span v-if="showErrors && errorCount" class="text-danger">{{ t('commands.editor.fixErrors', { n: errorCount }) }}</span>
          <template v-else>{{ t('commands.editor.saveHint', { mod: modKey() }) }}</template>
        </span>
        <button class="btn" @click="requestClose">{{ t('common.actions.cancel') }}</button>
        <button class="btn btn-primary" :disabled="saving" @click="save">{{ t('common.actions.save') }}</button>
      </template>
    </template>
  </Modal>
</template>
