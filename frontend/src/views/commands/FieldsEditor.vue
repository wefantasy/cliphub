<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowDown, ArrowUp, Plus, Trash2 } from 'lucide-vue-next'
import { FORM_FIELD_TYPES, type Command, type FormField } from '@/api'
import Toggle from '@/components/ui/Toggle.vue'
import Select from '@/components/ui/Select.vue'
import TagInput from '@/components/ui/TagInput.vue'
import Spinner from '@/components/ui/Spinner.vue'
import { newField, scriptEnvName } from './commandMeta'
import type { EditorIssues } from './editorValidation'

/** Explicit form fields (cmd.fields) + live preview of all fields the runner will ask for. */
const props = defineProps<{ draft: Command; detected: FormField[]; detecting: boolean; issues: EditorIssues }>()
const { t } = useI18n()

const fields = computed(() => props.draft.fields ?? [])
const explicitNames = computed(() => new Set(fields.value.map((f) => f.name.trim())))
const fieldTypeOptions = computed(() => FORM_FIELD_TYPES.map((ft) => ({ value: ft, label: t('commands.fieldType.' + ft) })))

function add() {
  props.draft.fields = [...fields.value, newField()]
}
function removeAt(i: number) {
  props.draft.fields = fields.value.filter((_, idx) => idx !== i)
}
function move(i: number, delta: number) {
  const list = [...fields.value]
  const j = i + delta
  if (j < 0 || j >= list.length) return
  ;[list[i], list[j]] = [list[j], list[i]]
  props.draft.fields = list
}
/** Turns a placeholder-derived field into an explicit one so it can be customized. */
function customize(f: FormField) {
  props.draft.fields = [...fields.value, { ...f, options: f.options ?? [] }]
}
const msg = (key: string) => props.issues[key]
</script>

<template>
  <div class="flex flex-col gap-4">
    <p class="hint">{{ t('commands.fields.intro') }}</p>

    <div v-for="(f, i) in fields" :key="i" class="card p-3">
      <div class="grid grid-cols-2 gap-2 md:grid-cols-4">
        <div>
          <label class="label" :for="`cmd-field-${i}-name`">{{ t('commands.fields.name') }}</label>
          <input
            :id="`cmd-field-${i}-name`"
            v-model="f.name"
            class="input input-sm font-mono"
            :class="msg(`field:${i}:name`) ? 'border-danger' : ''"
            spellcheck="false"
            placeholder="name"
          />
        </div>
        <div>
          <label class="label" :for="`cmd-field-${i}-label`">{{ t('commands.fields.label') }}</label>
          <input :id="`cmd-field-${i}-label`" v-model="f.label" class="input input-sm" />
        </div>
        <div>
          <label class="label" :for="`cmd-field-${i}-type`">{{ t('commands.fields.type') }}</label>
          <Select :id="`cmd-field-${i}-type`" v-model="f.type" :options="fieldTypeOptions" size="sm" />
        </div>
        <div>
          <label class="label" :for="`cmd-field-${i}-default`">{{ t('commands.fields.default') }}</label>
          <input :id="`cmd-field-${i}-default`" v-model="f.defaultValue" class="input input-sm" />
        </div>
        <div class="col-span-2">
          <label class="label" :for="`cmd-field-${i}-ph`">{{ t('commands.fields.placeholder') }}</label>
          <input :id="`cmd-field-${i}-ph`" v-model="f.placeholder" class="input input-sm" />
        </div>
        <div v-if="f.type === 'select'" class="col-span-2">
          <span class="label">{{ t('commands.fields.options') }}</span>
          <TagInput v-model="f.options" :placeholder="t('commands.fields.optionsPlaceholder')" />
        </div>
      </div>
      <p v-if="msg(`field:${i}:name`)" class="mt-1 text-xs text-danger">{{ t(msg(`field:${i}:name`)!.message) }}</p>
      <p v-if="msg(`field:${i}:options`)" class="mt-1 text-xs text-warning">{{ t(msg(`field:${i}:options`)!.message) }}</p>
      <div class="mt-2 flex items-center gap-2">
        <label class="flex items-center gap-2 text-xs text-muted">
          <Toggle v-model="f.required" size="sm" />{{ t('commands.fields.required') }}
        </label>
        <span v-if="draft.kind === 'script' && f.name.trim()" class="selectable truncate font-mono text-[0.6875rem] text-subtle">
          {{ scriptEnvName(f.name.trim()) }}
        </span>
        <span class="ml-auto flex items-center">
          <button type="button" class="btn btn-ghost btn-icon btn-xs text-muted" :disabled="i === 0" @click="move(i, -1)">
            <ArrowUp class="size-3.5" />
          </button>
          <button type="button" class="btn btn-ghost btn-icon btn-xs text-muted" :disabled="i === fields.length - 1" @click="move(i, 1)">
            <ArrowDown class="size-3.5" />
          </button>
          <button type="button" class="btn btn-ghost btn-icon btn-xs text-muted hover:text-danger" :title="t('common.actions.remove')" @click="removeAt(i)">
            <Trash2 class="size-3.5" />
          </button>
        </span>
      </div>
    </div>

    <div>
      <button type="button" class="btn btn-sm" @click="add"><Plus class="size-3.5" />{{ t('commands.fields.add') }}</button>
    </div>

    <section>
      <h3 class="panel-title mb-1.5 flex items-center gap-2">
        {{ t('commands.fields.detected') }}
        <Spinner v-if="detecting" />
      </h3>
      <p v-if="!detected.length" class="text-xs text-subtle">{{ t('commands.fields.noneDetected') }}</p>
      <div v-else class="overflow-hidden rounded-md border border-line">
        <table class="w-full text-left text-xs">
          <thead class="bg-hover text-muted">
            <tr>
              <th class="px-2 py-1 font-medium">{{ t('commands.fields.name') }}</th>
              <th class="px-2 py-1 font-medium">{{ t('commands.fields.label') }}</th>
              <th class="px-2 py-1 font-medium">{{ t('commands.fields.type') }}</th>
              <th class="px-2 py-1 font-medium">{{ t('commands.fields.default') }}</th>
              <th class="px-2 py-1" />
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in detected" :key="f.name" class="border-t border-line">
              <td class="selectable px-2 py-1 font-mono">{{ f.name }}</td>
              <td class="px-2 py-1">{{ f.label }}</td>
              <td class="px-2 py-1">
                {{ t('commands.fieldType.' + f.type) }}
                <span v-if="f.options?.length" class="text-subtle">({{ f.options.join(', ') }})</span>
              </td>
              <td class="px-2 py-1 text-muted">{{ f.defaultValue }}</td>
              <td class="px-2 py-1 text-right">
                <span v-if="explicitNames.has(f.name)" class="badge">{{ t('commands.fields.explicit') }}</span>
                <button v-else type="button" class="btn btn-xs btn-ghost text-accent" @click="customize(f)">
                  {{ t('commands.fields.customize') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="draft.kind === 'snippet' && detected.length" class="mt-1 text-xs text-warning">{{ t('commands.fields.snippetWarning') }}</p>
    </section>
  </div>
</template>
