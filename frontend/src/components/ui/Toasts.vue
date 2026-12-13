<script setup lang="ts">
import { CircleCheck, CircleX, Info, TriangleAlert, X } from 'lucide-vue-next'
import { useUiStore } from '@/stores/ui'

const ui = useUiStore()
const icons = { success: CircleCheck, error: CircleX, info: Info, warning: TriangleAlert }
const colors = { success: 'text-success', error: 'text-danger', info: 'text-info', warning: 'text-warning' }
</script>

<template>
  <div class="pointer-events-none fixed bottom-4 right-4 z-[80] flex w-80 flex-col gap-2">
    <TransitionGroup
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="translate-y-2 opacity-0"
      leave-active-class="transition duration-150 ease-in absolute"
      leave-to-class="opacity-0"
    >
      <div
        v-for="tst in ui.toasts"
        :key="tst.id"
        class="pointer-events-auto flex items-start gap-2.5 rounded-lg border border-line bg-elevated px-3 py-2.5 shadow-[var(--shadow-pop)]"
      >
        <component :is="icons[tst.kind]" class="mt-0.5 size-4 shrink-0" :class="colors[tst.kind]" />
        <div class="min-w-0 flex-1">
          <p v-if="tst.title" class="text-[0.8125rem] font-semibold">{{ tst.title }}</p>
          <p class="selectable break-words text-[0.8125rem] text-muted" :class="tst.title ? '' : 'text-fg'">{{ tst.message }}</p>
        </div>
        <button class="rounded p-0.5 text-subtle hover:bg-hover hover:text-fg" @click="ui.dismiss(tst.id)">
          <X class="size-3.5" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
