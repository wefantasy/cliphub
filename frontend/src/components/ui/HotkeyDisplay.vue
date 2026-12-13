<script setup lang="ts">
import { computed } from 'vue'
import { hotkeyTokens } from '@/utils/hotkey'

/** Renders "Ctrl+Shift+V" as <kbd> chips using platform symbols. */
const props = defineProps<{ hotkey?: string | null }>()
const tokens = computed(() => hotkeyTokens(props.hotkey))
</script>

<template>
  <span v-if="tokens.length" class="inline-flex items-center gap-0.5">
    <kbd v-for="(tk, i) in tokens" :key="i" class="kbd">{{ tk }}</kbd>
  </span>
</template>
