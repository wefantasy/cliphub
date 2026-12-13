<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/ui/Select.vue'

/** Font-family picker: system default (""), presets, or a custom CSS font-family typed by the user. */
const props = defineProps<{ presets: string[]; placeholder?: string }>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()

const CUSTOM = '__custom__'
const isPreset = (v: string) => v === '' || props.presets.includes(v)

const customMode = ref(!isPreset(model.value))
const customInput = ref<HTMLInputElement | null>(null)
let lastEmitted: string | null = null

// External changes (discard, reset after save) re-derive the mode; our own emits keep it.
watch(model, (v) => {
  if (v !== lastEmitted) customMode.value = !isPreset(v)
  lastEmitted = null
})

const selectValue = computed(() => (customMode.value ? CUSTOM : model.value))
const fontOptions = computed(() => [
  { value: '', label: t('settings.appearance.fontSystemDefault') },
  ...props.presets.map((f) => ({ value: f, label: f })),
  { value: CUSTOM, label: t('settings.appearance.fontCustom') },
])

function emit(v: string) {
  lastEmitted = v
  model.value = v
}

async function onSelect(v: string) {
  if (v === CUSTOM) {
    customMode.value = true
    await nextTick()
    customInput.value?.focus()
    return
  }
  customMode.value = false
  emit(v)
}
</script>

<template>
  <div class="flex w-56 flex-col gap-1.5">
    <Select :model-value="selectValue" :options="fontOptions" @update:model-value="onSelect" />
    <input
      v-if="customMode"
      ref="customInput"
      class="input"
      :value="model"
      :placeholder="placeholder"
      spellcheck="false"
      @input="emit(($event.target as HTMLInputElement).value)"
    />
  </div>
</template>
