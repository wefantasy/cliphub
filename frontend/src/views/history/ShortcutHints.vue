<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { hotkeyTokens, isMac } from '@/utils/hotkey'

/** Compact one-line keyboard shortcut legend shown under the history panes. */
const { t } = useI18n()

const hints = computed(() => {
  const mod = isMac() ? 'Cmd' : 'Ctrl'
  return [
    { keys: ['↑', '↓'], label: t('history.hints.navigate') },
    { keys: hotkeyTokens('Enter'), label: t('history.hints.paste') },
    { keys: hotkeyTokens('Shift+Enter'), label: t('history.hints.plain') },
    { keys: hotkeyTokens(`${mod}+C`), label: t('history.hints.copy') },
    { keys: hotkeyTokens(`${mod}+P`), label: t('history.hints.pin') },
    { keys: hotkeyTokens(`${mod}+D`), label: t('history.hints.favorite') },
    { keys: hotkeyTokens(`${mod}+Backspace`), label: t('history.hints.delete') },
    { keys: hotkeyTokens(`${mod}+F`), label: t('history.hints.search') },
    { keys: hotkeyTokens('Esc'), label: t('history.hints.close') },
  ]
})
</script>

<template>
  <footer class="flex h-7 shrink-0 items-center gap-3.5 overflow-hidden border-t border-line px-3 whitespace-nowrap">
    <span v-for="h in hints" :key="h.label" class="flex shrink-0 items-center gap-1 text-[0.6875rem] text-subtle">
      <kbd v-for="k in h.keys" :key="k" class="kbd">{{ k }}</kbd>
      {{ h.label }}
    </span>
  </footer>
</template>
