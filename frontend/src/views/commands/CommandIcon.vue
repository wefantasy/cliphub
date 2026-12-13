<script setup lang="ts">
import { computed, type Component } from 'vue'
import type { CommandKind } from '@/api'
import { KIND_ICONS, NAMED_ICONS } from './commandMeta'

/**
 * Renders Command.icon / CommandFolder.icon: a known lucide name ("braces"), an emoji / short
 * text, or the fallback (kind icon) when empty or an unknown icon name.
 */
const props = defineProps<{ icon?: string | null; kind?: CommandKind; fallback?: Component }>()

const segmenter = new Intl.Segmenter(undefined, { granularity: 'grapheme' })
const firstGrapheme = (s: string) => segmenter.segment(s)[Symbol.iterator]().next().value?.segment ?? ''

const resolved = computed<{ component?: Component; text?: string }>(() => {
  const raw = (props.icon ?? '').trim()
  const named = NAMED_ICONS[raw.toLowerCase()]
  if (named) return { component: named }
  if (raw && !/^[a-z0-9-]+$/i.test(raw)) return { text: firstGrapheme(raw) }
  return { component: props.fallback ?? (props.kind ? KIND_ICONS[props.kind] : undefined) }
})
</script>

<template>
  <span class="inline-flex shrink-0 items-center justify-center leading-none">
    <component :is="resolved.component" v-if="resolved.component" class="size-[1em]" />
    <span v-else-if="resolved.text" class="text-[1em]">{{ resolved.text }}</span>
  </span>
</template>
