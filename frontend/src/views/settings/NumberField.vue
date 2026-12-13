<script setup lang="ts">
import { ref, watch } from 'vue'

/**
 * Numeric input with a unit suffix. Valid in-range values are committed while typing;
 * on blur/Enter the value is clamped to [min, max] and rounded to `decimals`.
 */
const props = withDefaults(
  defineProps<{ min: number; max: number; step?: number; decimals?: number; suffix?: string; disabled?: boolean }>(),
  { step: 1, decimals: 0 },
)
const model = defineModel<number>({ required: true })

const text = ref(format(model.value))
const focused = ref(false)

function format(v: number): string {
  return Number.isFinite(v) ? String(round(v)) : ''
}
function round(v: number): number {
  const f = 10 ** props.decimals
  return Math.round(v * f) / f
}
function clamp(v: number): number {
  return Math.min(props.max, Math.max(props.min, round(v)))
}

watch(model, (v) => {
  if (!focused.value) text.value = format(v)
})

function onInput(e: Event) {
  text.value = (e.target as HTMLInputElement).value
  const v = Number(text.value)
  if (text.value.trim() !== '' && Number.isFinite(v) && v >= props.min && v <= props.max) model.value = round(v)
}

function commit() {
  const v = Number(text.value)
  const next = text.value.trim() === '' || !Number.isFinite(v) ? clamp(model.value) : clamp(v)
  if (next !== model.value) model.value = next
  text.value = format(next)
}
</script>

<template>
  <div class="relative inline-flex w-36 items-center">
    <input
      type="number"
      class="input pr-12 text-right tabular-nums"
      :value="text"
      :min="min"
      :max="max"
      :step="step"
      :disabled="disabled"
      @input="onInput"
      @focus="focused = true"
      @blur="focused = false; commit()"
      @keydown.enter="commit()"
    />
    <span v-if="suffix" class="pointer-events-none absolute right-2.5 text-xs text-subtle">{{ suffix }}</span>
  </div>
</template>
