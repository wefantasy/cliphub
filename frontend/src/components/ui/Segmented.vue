<script setup lang="ts" generic="T extends string | number">
import type { Component } from 'vue'

/** Segmented control. <Segmented v-model="mode" :options="[{ value: 'a', label: 'A', icon: Sun }]" /> */
defineProps<{
  options: { value: T; label?: string; icon?: Component; title?: string }[]
  size?: 'sm' | 'md'
}>()
const model = defineModel<T>({ required: true })
</script>

<template>
  <div class="inline-flex items-center gap-0.5 rounded-lg bg-hover p-0.5">
    <button
      v-for="opt in options"
      :key="String(opt.value)"
      type="button"
      :title="opt.title ?? opt.label"
      class="inline-flex items-center justify-center gap-1.5 rounded-md font-medium transition-colors"
      :class="[
        size === 'sm' ? 'h-6 px-2 text-xs' : 'h-7 px-2.5 text-[0.8125rem]',
        model === opt.value ? 'bg-surface text-fg shadow-sm' : 'text-muted hover:text-fg',
      ]"
      @click="model = opt.value"
    >
      <component :is="opt.icon" v-if="opt.icon" class="size-3.5" />
      <span v-if="opt.label">{{ opt.label }}</span>
    </button>
  </div>
</template>
