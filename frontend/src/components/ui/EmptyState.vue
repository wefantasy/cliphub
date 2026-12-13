<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{ icon?: Component; title: string; description?: string }>()
</script>

<template>
  <div class="flex flex-col items-center justify-center gap-2 px-6 py-10 text-center">
    <div v-if="icon" class="mb-1 flex size-11 items-center justify-center rounded-full bg-hover text-subtle">
      <component :is="icon" class="size-5" />
    </div>
    <p class="text-sm font-medium text-fg">{{ title }}</p>
    <p v-if="description" class="max-w-xs text-xs text-muted">{{ description }}</p>
    <div v-if="$slots.default" class="mt-2"><slot /></div>
  </div>
</template>
