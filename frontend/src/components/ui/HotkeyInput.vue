<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { X, Keyboard } from 'lucide-vue-next'
import { hotkeyFromEvent } from '@/utils/hotkey'
import HotkeyDisplay from './HotkeyDisplay.vue'

/**
 * Click-to-record global hotkey input producing backend hotkey strings ("Alt+Shift+V").
 * Esc cancels recording, Backspace/Delete (without modifiers) clears.
 */
withDefaults(defineProps<{ disabled?: boolean; placeholder?: string; requireModifier?: boolean }>(), { requireModifier: true })
const model = defineModel<string>({ default: '' })
const { t } = useI18n()
const recording = ref(false)
const el = ref<HTMLButtonElement | null>(null)

function start() {
  recording.value = true
  // WebKit doesn't focus buttons on click; keys must reach this element.
  el.value?.focus()
}
function stop() {
  recording.value = false
}

function onKeydown(e: KeyboardEvent, requireModifier: boolean) {
  if (!recording.value) {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault()
      start()
    }
    return
  }
  e.preventDefault()
  e.stopPropagation()
  const hasMod = e.ctrlKey || e.altKey || e.metaKey || e.shiftKey
  if (e.key === 'Escape' && !hasMod) {
    stop()
    return
  }
  if ((e.key === 'Backspace' || e.key === 'Delete') && !hasMod) {
    model.value = ''
    stop()
    return
  }
  const hk = hotkeyFromEvent(e)
  if (!hk) return
  const isFn = /^F\d+$/.test(hk)
  if (requireModifier && !(e.ctrlKey || e.altKey || e.metaKey) && !isFn) return
  model.value = hk
  stop()
  el.value?.blur()
}
</script>

<template>
  <div class="relative inline-flex w-full items-center">
    <button
      ref="el"
      type="button"
      :disabled="disabled"
      class="input flex items-center gap-2 pr-8 text-left"
      :class="recording ? 'border-accent ring-2 ring-accent-soft' : ''"
      @click="recording ? stop() : start()"
      @blur="stop"
      @keydown="onKeydown($event, requireModifier)"
    >
      <Keyboard class="size-3.5 shrink-0 text-subtle" />
      <span v-if="recording" class="animate-pulse text-accent">{{ t('common.hotkey.recording') }}</span>
      <HotkeyDisplay v-else-if="model" :hotkey="model" />
      <span v-else class="text-subtle">{{ placeholder ?? t('common.hotkey.placeholder') }}</span>
    </button>
    <button
      v-if="model && !disabled && !recording"
      type="button"
      class="btn btn-ghost btn-icon btn-xs absolute right-1"
      :title="t('common.hotkey.clear')"
      @click="model = ''"
    >
      <X class="size-3.5" />
    </button>
  </div>
</template>
