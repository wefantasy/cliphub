<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FlaskConical, TriangleAlert } from 'lucide-vue-next'
import { commandApi, errorMessage, type Command, type ExecutionResult, type FormField } from '@/api'
import Spinner from '@/components/ui/Spinner.vue'
import FormFieldInput from './FormFieldInput.vue'
import ExecutionResultView from './ExecutionResultView.vue'
import { initialFormValues } from './commandMeta'

/**
 * Dry run of the unsaved draft via CommandService.TestCommand: the output mode is skipped and no
 * log is written — but scripts and actions still really execute (runner only skips output).
 */
const props = defineProps<{ payload: Command; fields: FormField[] }>()
const { t } = useI18n()

const sample = ref('')
const values = ref<Record<string, string>>({})
const result = ref<ExecutionResult | null>(null)
const error = ref('')
const testing = ref(false)

watch(
  () => props.fields,
  (fields) => (values.value = initialFormValues(fields, values.value)),
  { immediate: true },
)

async function run() {
  testing.value = true
  error.value = ''
  try {
    result.value = await commandApi.test(props.payload, { ...values.value }, sample.value)
  } catch (e) {
    result.value = null
    error.value = errorMessage(e)
  } finally {
    testing.value = false
  }
}
defineExpose({ run })
</script>

<template>
  <div class="flex flex-col gap-4">
    <p
      v-if="payload.kind === 'script' || payload.kind === 'action'"
      class="flex items-start gap-1.5 rounded-md bg-warning-soft px-2.5 py-1.5 text-xs text-warning"
    >
      <TriangleAlert class="mt-px size-3.5 shrink-0" />{{ t('commands.test.sideEffects') }}
    </p>
    <p v-else class="hint">{{ t('commands.test.intro') }}</p>

    <div>
      <label class="label" for="cmd-test-sample">{{ t('commands.test.sample') }}</label>
      <textarea
        id="cmd-test-sample"
        v-model="sample"
        rows="3"
        spellcheck="false"
        class="input content-text resize-y font-mono"
        :placeholder="t('commands.test.samplePlaceholder')"
      />
    </div>

    <div v-if="fields.length" class="grid grid-cols-1 gap-3 md:grid-cols-2">
      <div v-for="f in fields" :key="f.name">
        <label class="label" :for="`cmd-test-${f.name}`">{{ f.label || f.name }}</label>
        <FormFieldInput :id="`cmd-test-${f.name}`" v-model="values[f.name]" :field="f" />
      </div>
    </div>

    <div class="flex items-center gap-2">
      <button type="button" class="btn btn-primary btn-sm" :disabled="testing" @click="run">
        <Spinner v-if="testing" />
        <FlaskConical v-else class="size-3.5" />
        {{ t('commands.test.run') }}
      </button>
      <span class="text-xs text-subtle">{{ t('commands.test.noSideEffectsNote') }}</span>
    </div>

    <p v-if="error" class="code selectable rounded-md bg-danger-soft px-3 py-2 text-danger">{{ error }}</p>
    <ExecutionResultView v-if="result" :result="result" />
  </div>
</template>
