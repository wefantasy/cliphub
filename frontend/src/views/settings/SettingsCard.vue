<script setup lang="ts">
/** Titled group of settings rows. */
defineProps<{ title?: string; description?: string }>()
</script>

<template>
  <section class="space-y-2">
    <div v-if="title || description || $slots.actions" class="flex items-end gap-2 px-1">
      <div class="min-w-0 flex-1">
        <h3 v-if="title" class="panel-title">{{ title }}</h3>
        <p v-if="description" class="hint mt-0.5">{{ description }}</p>
      </div>
      <slot name="actions" />
    </div>
    <div class="card divide-y divide-line">
      <slot />
    </div>
  </section>
</template>
