<script setup lang="ts">
/**
 * One settings row: label + hint on the left, control on the right.
 * `stacked` puts the control below the label (for wide editors such as tag lists).
 */
defineProps<{ label: string; hint?: string; stacked?: boolean }>()
</script>

<template>
  <div class="px-4 py-3">
    <div class="flex items-center gap-4">
      <div class="min-w-0 flex-1">
        <div class="text-[0.8125rem] font-medium text-fg">{{ label }}</div>
        <p v-if="hint" class="hint mt-0.5">{{ hint }}</p>
        <slot name="hint" />
      </div>
      <div v-if="!stacked && $slots.default" class="flex shrink-0 items-center justify-end gap-2">
        <slot />
      </div>
    </div>
    <div v-if="stacked && $slots.default" class="mt-2.5">
      <slot />
    </div>
  </div>
</template>
