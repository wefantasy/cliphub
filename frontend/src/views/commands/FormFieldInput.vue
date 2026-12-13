<script setup lang="ts">
import { computed } from 'vue'
import type { FormField } from '@/api'
import Toggle from '@/components/ui/Toggle.vue'
import Select from '@/components/ui/Select.vue'

/** Input control for one command form field. Values are strings; checkbox → "true" / "false". */
const props = defineProps<{ field: FormField; id: string; invalid?: boolean; autofocus?: boolean }>()
const model = defineModel<string>({ default: '' })

const checked = computed({
  get: () => model.value === 'true',
  set: (v: boolean) => (model.value = v ? 'true' : 'false'),
})
const options = computed(() => {
  const opts = props.field.options ?? []
  // Keep a non-listed default selectable instead of silently replacing it.
  return model.value && !opts.includes(model.value) ? [model.value, ...opts] : opts
})
const selectOptions = computed(() => {
  const list = options.value.map((o) => ({ value: o, label: o }))
  return props.field.required ? list : [{ value: '', label: props.field.placeholder || '—' }, ...list]
})
</script>

<template>
  <div v-if="field.type === 'checkbox'" class="flex h-8 items-center">
    <Toggle :id="id" v-model="checked" :label="field.label || field.name" />
  </div>
  <textarea
    v-else-if="field.type === 'textarea'"
    :id="id"
    v-model="model"
    rows="4"
    class="input content-text resize-y"
    :class="invalid ? 'border-danger' : ''"
    :placeholder="field.placeholder"
    :autofocus="autofocus"
  />
  <Select
    v-else-if="field.type === 'select'"
    :id="id"
    v-model="model"
    :options="selectOptions"
    :invalid="invalid"
    :autofocus="autofocus"
    :placeholder="field.placeholder || '—'"
  />
  <input
    v-else
    :id="id"
    v-model="model"
    :type="field.type === 'number' ? 'number' : field.type === 'date' ? 'date' : 'text'"
    class="input"
    :class="invalid ? 'border-danger' : ''"
    :placeholder="field.placeholder"
    :autofocus="autofocus"
  />
</template>
