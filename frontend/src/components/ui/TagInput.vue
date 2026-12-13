<script setup lang="ts">
import { ref } from 'vue'
import { X } from 'lucide-vue-next'

/** Chip list editor for string[]. Enter/comma adds, Backspace on empty removes last. */
const props = withDefaults(defineProps<{ placeholder?: string; mono?: boolean; disabled?: boolean; allowComma?: boolean }>(), {
  allowComma: false,
})
const model = defineModel<string[] | null | undefined>({ default: () => [] })
const draft = ref('')

function add() {
  const v = draft.value.trim()
  if (!v) return
  const list = [...(model.value ?? [])]
  if (!list.includes(v)) list.push(v)
  model.value = list
  draft.value = ''
}
function removeAt(i: number) {
  const list = [...(model.value ?? [])]
  list.splice(i, 1)
  model.value = list
}
function onKeydown(e: KeyboardEvent) {
  if (e.isComposing || e.keyCode === 229) return
  if (e.key === 'Enter' || (!props.allowComma && e.key === ',')) {
    e.preventDefault()
    add()
  } else if (e.key === 'Backspace' && !draft.value && (model.value?.length ?? 0) > 0) {
    removeAt((model.value?.length ?? 1) - 1)
  }
}
</script>

<template>
  <div
    class="flex min-h-8 w-full flex-wrap items-center gap-1 rounded-md border border-line bg-surface px-1.5 py-1 focus-within:border-subtle focus-within:ring-2 focus-within:ring-accent-soft"
    :class="disabled ? 'opacity-60' : ''"
  >
    <span
      v-for="(tag, i) in model ?? []"
      :key="tag + i"
      class="inline-flex h-6 max-w-full items-center gap-1 rounded bg-hover pl-2 pr-1 text-xs"
      :class="mono ? 'font-mono' : ''"
    >
      <span class="truncate">{{ tag }}</span>
      <button v-if="!disabled" type="button" class="rounded p-0.5 text-subtle hover:bg-active hover:text-fg" @click="removeAt(i)">
        <X class="size-3" />
      </button>
    </span>
    <input
      v-model="draft"
      :disabled="disabled"
      class="h-6 min-w-24 flex-1 bg-transparent px-1 text-[0.8125rem] outline-none placeholder:text-subtle"
      :class="mono ? 'font-mono' : ''"
      :placeholder="placeholder"
      @keydown="onKeydown"
      @blur="add"
    />
  </div>
</template>
