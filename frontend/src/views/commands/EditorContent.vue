<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ACTION_KINDS, SCRIPT_LANGS, type ActionKind, type Command, type ScriptLang } from '@/api'
import Segmented from '@/components/ui/Segmented.vue'
import Select from '@/components/ui/Select.vue'
import TemplateField from './TemplateField.vue'
import HeadersEditor from './HeadersEditor.vue'
import { EMBEDDED_JS_API, HTTP_METHODS, SCRIPT_ENV_VARS, SCRIPT_PLACEHOLDERS, type HeaderRow } from './commandMeta'
import type { EditorIssues } from './editorValidation'

/** Kind-specific part of the command editor (content / script / action). Mutates `draft` in place. */
const props = defineProps<{ draft: Command; issues: EditorIssues; os: string }>()
const headerRows = defineModel<HeaderRow[]>('headerRows', { required: true })
const { t } = useI18n()

const scriptLang = computed({
  get: () => (props.draft.scriptLang || 'shell') as ScriptLang,
  set: (v: ScriptLang) => {
    props.draft.scriptLang = v
    if (v === 'javascript' && !props.draft.runtimeMode) props.draft.runtimeMode = 'embedded'
  },
})
const runtimeMode = computed({
  get: () => (props.draft.runtimeMode || 'embedded') as 'embedded' | 'node',
  set: (v) => (props.draft.runtimeMode = v),
})
const isEmbeddedJs = computed(() => props.draft.scriptLang === 'javascript' && runtimeMode.value === 'embedded')
const timeout = computed({
  get: () => (props.draft.timeoutSeconds ? String(props.draft.timeoutSeconds) : ''),
  set: (v: string) => (props.draft.timeoutSeconds = Math.max(0, Math.floor(Number(v) || 0))),
})
const actionKind = computed({
  get: () => (props.draft.actionKind || 'open_url') as ActionKind,
  set: (v: ActionKind) => {
    props.draft.actionKind = v
    if (v === 'http' && !props.draft.actionMethod) props.draft.actionMethod = 'GET'
  },
})
const actionMethod = computed({
  get: () => props.draft.actionMethod || 'GET',
  set: (v: string) => (props.draft.actionMethod = v),
})
const scriptLangOptions = computed(() => SCRIPT_LANGS.map((l) => ({ value: l, label: t('commands.scriptLang.' + l) })))
const httpMethodOptions = HTTP_METHODS.map((m) => ({ value: m, label: m }))
const msg = (key: string) => props.issues[key]
</script>

<template>
  <div class="flex flex-col gap-4">
    <!-- Snippet -->
    <template v-if="draft.kind === 'snippet'">
      <div>
        <label class="label" for="cmd-content">{{ t('commands.editor.snippetContent') }}</label>
        <textarea
          id="cmd-content"
          v-model="draft.content"
          rows="12"
          spellcheck="false"
          class="input content-text resize-y font-mono"
          :placeholder="t('commands.editor.snippetPlaceholder')"
        />
        <p class="hint mt-1">{{ t('commands.editor.snippetHint') }}</p>
      </div>
    </template>

    <!-- Template -->
    <template v-else-if="draft.kind === 'template'">
      <div>
        <label class="label" for="cmd-content">{{ t('commands.editor.templateContent') }}</label>
        <TemplateField id="cmd-content" v-model="draft.content" multiline :rows="12" :placeholder="t('commands.editor.templatePlaceholder')" />
        <p class="hint mt-1">{{ t('commands.editor.templateHint') }}</p>
      </div>
    </template>

    <!-- Script -->
    <template v-else-if="draft.kind === 'script'">
      <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
        <div>
          <label class="label" for="cmd-script-lang">{{ t('commands.editor.scriptLang') }}</label>
          <Select id="cmd-script-lang" v-model="scriptLang" :options="scriptLangOptions" />
          <p v-if="draft.scriptLang === 'applescript' && os !== 'darwin'" class="mt-1 text-xs text-warning">
            {{ t('commands.editor.applescriptMacOnly') }}
          </p>
        </div>
        <div v-if="draft.scriptLang === 'javascript'">
          <span class="label">{{ t('commands.editor.runtime') }}</span>
          <Segmented
            v-model="runtimeMode"
            size="sm"
            :options="[
              { value: 'embedded', label: t('commands.runtime.embedded') },
              { value: 'node', label: t('commands.runtime.node') },
            ]"
          />
          <p class="hint mt-1">{{ t(isEmbeddedJs ? 'commands.runtime.embeddedHint' : 'commands.runtime.nodeHint') }}</p>
        </div>
      </div>
      <div>
        <label class="label" for="cmd-content">{{ t('commands.editor.code') }}</label>
        <textarea
          id="cmd-content"
          v-model="draft.content"
          rows="12"
          spellcheck="false"
          class="input code resize-y"
          :class="msg('content') ? 'border-danger' : ''"
          :placeholder="SCRIPT_PLACEHOLDERS[scriptLang]"
        />
        <p v-if="msg('content')" class="mt-1 text-xs text-danger">{{ t(msg('content')!.message) }}</p>
        <p class="hint mt-1">{{ t(isEmbeddedJs ? 'commands.editor.scriptOutputHintJs' : 'commands.editor.scriptOutputHint') }}</p>
      </div>
      <div class="grid grid-cols-1 gap-3 md:grid-cols-[1fr_10rem]">
        <div v-if="!isEmbeddedJs">
          <label class="label" for="cmd-workdir">{{ t('commands.editor.workingDir') }}</label>
          <input id="cmd-workdir" v-model="draft.workingDir" class="input font-mono" spellcheck="false" :placeholder="t('commands.editor.workingDirPlaceholder')" />
        </div>
        <div>
          <label class="label" for="cmd-timeout">{{ t('commands.editor.timeout') }}</label>
          <input id="cmd-timeout" v-model="timeout" type="number" min="0" class="input" placeholder="15" />
        </div>
      </div>
      <div class="card px-3 py-2.5">
        <div class="panel-title mb-1.5">{{ t(isEmbeddedJs ? 'commands.editor.jsApiTitle' : 'commands.editor.envTitle') }}</div>
        <dl class="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
          <template v-if="isEmbeddedJs">
            <template v-for="item in EMBEDDED_JS_API" :key="item.id">
              <dt class="selectable font-mono text-accent">{{ item.name }}</dt>
              <dd class="text-muted">{{ t('commands.editor.jsApi.' + item.id) }}</dd>
            </template>
          </template>
          <template v-else>
            <template v-for="item in SCRIPT_ENV_VARS" :key="item.id">
              <dt class="selectable font-mono text-accent">{{ item.name }}</dt>
              <dd class="text-muted">{{ t('commands.editor.env.' + item.id) }}</dd>
            </template>
            <dt class="font-mono text-accent">stdin</dt>
            <dd class="text-muted">{{ t('commands.editor.env.stdin') }}</dd>
          </template>
        </dl>
      </div>
    </template>

    <!-- Action -->
    <template v-else>
      <div>
        <span class="label">{{ t('commands.editor.actionKind') }}</span>
        <Segmented
          v-model="actionKind"
          size="sm"
          :options="ACTION_KINDS.map((k) => ({ value: k, label: t('commands.actionKind.' + k) }))"
        />
      </div>
      <div :class="actionKind === 'http' ? 'grid grid-cols-[7rem_1fr] gap-2' : ''">
        <div v-if="actionKind === 'http'">
          <label class="label" for="cmd-method">{{ t('commands.editor.method') }}</label>
          <Select id="cmd-method" v-model="actionMethod" :options="httpMethodOptions" :min-menu-width="112" class="font-mono" />
        </div>
        <div class="min-w-0">
          <label class="label" for="cmd-target">{{ t('commands.editor.target.' + actionKind) }}</label>
          <TemplateField
            id="cmd-target"
            v-model="draft.actionTarget"
            :invalid="!!msg('actionTarget')"
            :placeholder="t('commands.editor.targetPlaceholder.' + actionKind)"
          />
        </div>
      </div>
      <p v-if="msg('actionTarget')" class="-mt-2 text-xs text-danger">{{ t(msg('actionTarget')!.message) }}</p>
      <p class="hint -mt-2">{{ t('commands.editor.targetHint.' + actionKind) }}</p>
      <template v-if="actionKind === 'http'">
        <div>
          <span class="label">{{ t('commands.editor.headers') }}</span>
          <HeadersEditor v-model="headerRows" />
        </div>
        <div>
          <label class="label" for="cmd-body">{{ t('commands.editor.body') }}</label>
          <TemplateField id="cmd-body" v-model="draft.actionBody" multiline :rows="6" />
          <p class="hint mt-1">{{ t('commands.editor.httpHint') }}</p>
        </div>
      </template>
      <div class="w-40">
        <label class="label" for="cmd-timeout">{{ t('commands.editor.timeout') }}</label>
        <input id="cmd-timeout" v-model="timeout" type="number" min="0" class="input" placeholder="15" />
      </div>
    </template>
  </div>
</template>
