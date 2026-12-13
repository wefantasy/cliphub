<script setup lang="ts">
import { nextTick, ref } from 'vue'
import VariableMenu from './VariableMenu.vue'

/**
 * Text input / textarea with an "Insert variable" menu that inserts placeholder tokens at the
 * last caret position. Used for template content and action target/body.
 */
withDefaults(
  defineProps<{ multiline?: boolean; rows?: number; placeholder?: string; id?: string; invalid?: boolean; variables?: boolean }>(),
  { rows: 8, variables: true },
)
const model = defineModel<string>({ default: '' })
const el = ref<HTMLInputElement | HTMLTextAreaElement | null>(null)
let selStart: number | null = null
let selEnd: number | null = null

function remember() {
  if (!el.value) return
  selStart = el.value.selectionStart
  selEnd = el.value.selectionEnd
}

async function insert(token: string) {
  const value = model.value ?? ''
  const start = selStart ?? value.length
  const end = selEnd ?? start
  model.value = value.slice(0, start) + token + value.slice(end)
  const caret = start + token.length
  selStart = selEnd = caret
  await nextTick()
  el.value?.focus()
  el.value?.setSelectionRange(caret, caret)
}

defineExpose({ focus: () => el.value?.focus() })
</script>

<template>
  <div class="relative">
    <textarea
      v-if="multiline"
      :id="id"
      ref="el"
      v-model="model"
      :rows="rows"
      spellcheck="false"
      class="input content-text resize-y font-mono"
      :class="[invalid ? 'border-danger' : '', variables ? 'pt-7' : '']"
      :placeholder="placeholder"
      @blur="remember"
      @select="remember"
      @keyup="remember"
      @click="remember"
    />
    <input
      v-else
      :id="id"
      ref="el"
      v-model="model"
      spellcheck="false"
      class="input font-mono"
      :class="[invalid ? 'border-danger' : '', variables ? 'pr-28' : '']"
      :placeholder="placeholder"
      @blur="remember"
      @select="remember"
      @keyup="remember"
      @click="remember"
    />
    <div v-if="variables" class="absolute right-1" :class="multiline ? 'top-1' : 'top-1/2 -translate-y-1/2'">
      <VariableMenu @insert="insert" />
    </div>
  </div>
</template>
