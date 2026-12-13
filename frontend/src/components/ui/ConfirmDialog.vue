<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { TriangleAlert } from 'lucide-vue-next'
import { useUiStore } from '@/stores/ui'
import Modal from './Modal.vue'

const ui = useUiStore()
const { t } = useI18n()
const open = computed({
  get: () => !!ui.pendingConfirm,
  set: (v) => {
    if (!v) ui.resolveConfirm(false)
  },
})
</script>

<template>
  <Modal v-model:open="open" size="sm" :closable="true" elevated>
    <template #header>
      <h2 class="flex flex-1 items-center gap-2 text-sm font-semibold">
        <TriangleAlert v-if="ui.pendingConfirm?.danger" class="size-4 text-danger" />
        {{ ui.pendingConfirm?.title }}
      </h2>
    </template>
    <p v-if="ui.pendingConfirm?.message" class="text-[0.8125rem] text-muted">{{ ui.pendingConfirm?.message }}</p>
    <template #footer>
      <button class="btn" @click="ui.resolveConfirm(false)">{{ ui.pendingConfirm?.cancelText ?? t('common.actions.cancel') }}</button>
      <button
        class="btn"
        :class="ui.pendingConfirm?.danger ? 'btn-danger' : 'btn-primary'"
        autofocus
        @click="ui.resolveConfirm(true)"
      >
        {{ ui.pendingConfirm?.confirmText ?? t('common.actions.confirm') }}
      </button>
    </template>
  </Modal>
</template>
