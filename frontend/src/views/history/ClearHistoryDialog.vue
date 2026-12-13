<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { TriangleAlert } from 'lucide-vue-next'
import { clipboardApi, errorMessage } from '@/api'
import { useHistoryStore } from '@/stores/history'
import { useSettingsStore } from '@/stores/settings'
import { useUiStore } from '@/stores/ui'
import Modal from '@/components/ui/Modal.vue'
import Toggle from '@/components/ui/Toggle.vue'

const open = defineModel<boolean>('open', { default: false })

const { t } = useI18n()
const history = useHistoryStore()
const settings = useSettingsStore()
const ui = useUiStore()

const keepPinned = ref(true)
const keepFavorites = ref(true)
const busy = ref(false)

watch(open, (v) => {
  if (!v) return
  keepPinned.value = settings.settings?.retention.keepPinned ?? true
  keepFavorites.value = settings.settings?.retention.keepFavorites ?? true
})

async function confirmClear() {
  busy.value = true
  try {
    await clipboardApi.clearHistory(keepPinned.value, keepFavorites.value)
    open.value = false
    ui.success(t('history.clear.done'))
    // The backend also emits "clipboard:cleared"; refreshing here covers a missed event.
    await history.refresh()
  } catch (e) {
    ui.error(errorMessage(e))
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal v-model:open="open" size="sm">
    <template #header>
      <h2 class="flex flex-1 items-center gap-2 text-sm font-semibold">
        <TriangleAlert class="size-4 text-danger" />
        {{ t('history.clear.title') }}
      </h2>
    </template>
    <p class="text-[0.8125rem] text-muted">{{ t('history.clear.message') }}</p>
    <div class="mt-3 space-y-2">
      <label class="flex items-center justify-between gap-3 text-[0.8125rem]">
        <span>{{ t('history.clear.keepPinned') }}</span>
        <Toggle v-model="keepPinned" :label="t('history.clear.keepPinned')" />
      </label>
      <label class="flex items-center justify-between gap-3 text-[0.8125rem]">
        <span>{{ t('history.clear.keepFavorites') }}</span>
        <Toggle v-model="keepFavorites" :label="t('history.clear.keepFavorites')" />
      </label>
    </div>
    <template #footer>
      <button class="btn" @click="open = false">{{ t('common.actions.cancel') }}</button>
      <button class="btn btn-danger" :disabled="busy" autofocus @click="confirmClear">{{ t('history.clear.confirm') }}</button>
    </template>
  </Modal>
</template>
