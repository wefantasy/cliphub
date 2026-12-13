<script setup lang="ts">
/** iOS-style switch. <Toggle v-model="x" :disabled="..." /> */
withDefaults(defineProps<{ disabled?: boolean; size?: 'sm' | 'md'; label?: string }>(), { size: 'md' })
const model = defineModel<boolean>({ default: false })
</script>

<template>
  <button
    type="button"
    role="switch"
    :aria-checked="model"
    :aria-label="label"
    :disabled="disabled"
    class="relative inline-flex shrink-0 items-center rounded-full transition-colors disabled:cursor-not-allowed disabled:opacity-50"
    :class="[model ? 'bg-accent' : 'bg-line-strong', size === 'sm' ? 'h-4 w-7' : 'h-5 w-9']"
    @click="model = !model"
  >
    <span
      class="inline-block rounded-full shadow transition-transform"
      :class="[
        model ? 'bg-on-accent' : 'bg-white',
        size === 'sm'
          ? ['size-3', model ? 'translate-x-3.5' : 'translate-x-0.5']
          : ['size-4', model ? 'translate-x-[1.125rem]' : 'translate-x-0.5'],
      ]"
    />
  </button>
</template>
