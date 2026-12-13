<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Play } from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'
import { useCommandsStore } from '@/stores/commands'
import { isModPressed, modKey } from '@/utils/hotkey'
import Modal from '@/components/ui/Modal.vue'
import FormFieldInput from './FormFieldInput.vue'
import CommandIcon from './CommandIcon.vue'
import { initialFormValues, validateFormValues } from './commandMeta'

/**
 * Global "run command with inputs" dialog (mounted in App.vue). Opens whenever
 * useAppStore().formRequest is set — by the command:form_requested hotkey event or by the
 * Commands view — and runs the command with the collected values.
 */
const { t } = useI18n()
const app = useAppStore()
const store = useCommandsStore()

const values = ref<Record<string, string>>({})
const errors = ref<Record<string, string>>({})
const submitting = ref(false)

const request = computed(() => app.formRequest)
const open = computed({
  get: () => !!app.formRequest,
  set: (v: boolean) => {
    if (!v) app.requestForm(null)
  },
})

watch(request, (req) => {
  values.value = req ? initialFormValues(req.fields) : {}
  errors.value = {}
  submitting.value = false
})

async function submit() {
  const req = request.value
  if (!req || submitting.value) return
  errors.value = validateFormValues(req.fields, values.value)
  if (Object.keys(errors.value).length) {
    document.getElementById(`cmd-form-${Object.keys(errors.value)[0]}`)?.focus()
    return
  }
  submitting.value = true
  const vals = { ...values.value }
  app.requestForm(null)
  await store.execute(req.command, vals)
}

function onKeydown(e: KeyboardEvent) {
  if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) return
  const target = e.target as HTMLElement
  if (target.tagName === 'BUTTON') return
  if (target.tagName === 'TEXTAREA' && !isModPressed(e)) return
  e.preventDefault()
  submit()
}
</script>

<template>
  <Modal v-model:open="open" size="md">
    <template #header>
      <h2 v-if="request" class="flex min-w-0 flex-1 items-center gap-2 text-sm font-semibold">
        <CommandIcon :icon="request.command.icon" :kind="request.command.kind" class="text-accent" />
        <span class="truncate">{{ request.command.name }}</span>
      </h2>
    </template>
    <form v-if="request" class="flex flex-col gap-3" @submit.prevent="submit" @keydown="onKeydown">
      <p v-if="request.command.description" class="text-xs text-muted">{{ request.command.description }}</p>
      <div v-for="(f, i) in request.fields" :key="f.name">
        <label class="label" :for="`cmd-form-${f.name}`">
          {{ f.label || f.name }}<span v-if="f.required" class="text-danger"> *</span>
        </label>
        <FormFieldInput
          :id="`cmd-form-${f.name}`"
          v-model="values[f.name]"
          :field="f"
          :invalid="!!errors[f.name]"
          :autofocus="i === 0"
          @update:model-value="delete errors[f.name]"
        />
        <p v-if="errors[f.name]" class="mt-1 text-xs text-danger">{{ t(errors[f.name]) }}</p>
      </div>
    </form>
    <template #footer>
      <span class="mr-auto text-xs text-subtle">{{ t('commands.form.submitHint', { mod: modKey() }) }}</span>
      <button class="btn" @click="open = false">{{ t('common.actions.cancel') }}</button>
      <button class="btn btn-primary" :disabled="submitting" @click="submit">
        <Play class="size-3.5" />{{ t('common.actions.run') }}
      </button>
    </template>
  </Modal>
</template>
