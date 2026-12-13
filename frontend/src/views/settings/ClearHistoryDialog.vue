<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Trash2 } from 'lucide-vue-next'
import Modal from '@/components/ui/Modal.vue'

/** Confirmation for clearing clipboard history, with keep-pinned / keep-favorites options. */
const props = defineProps<{ defaultKeepPinned: boolean; defaultKeepFavorites: boolean; busy?: boolean }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ confirm: [keepPinned: boolean, keepFavorites: boolean] }>()
const { t } = useI18n()

const keepPinned = ref(true)
const keepFavorites = ref(true)

watch(open, (v) => {
  if (v) {
    keepPinned.value = props.defaultKeepPinned
    keepFavorites.value = props.defaultKeepFavorites
  }
})
</script>

<template>
  <Modal v-model:open="open" :title="t('settings.storage.clearTitle')" size="sm">
    <p class="text-[0.8125rem] text-muted">{{ t('settings.storage.clearMessage') }}</p>
    <div class="mt-3 space-y-2">
      <label class="flex items-center gap-2 text-[0.8125rem]">
        <input v-model="keepPinned" type="checkbox" class="size-4 accent-accent" />
        {{ t('settings.storage.keepPinned') }}
      </label>
      <label class="flex items-center gap-2 text-[0.8125rem]">
        <input v-model="keepFavorites" type="checkbox" class="size-4 accent-accent" />
        {{ t('settings.storage.keepFavorites') }}
      </label>
    </div>
    <p class="hint mt-3">{{ t('common.confirm.irreversible') }}</p>
    <template #footer>
      <button type="button" class="btn" @click="open = false">{{ t('common.actions.cancel') }}</button>
      <button type="button" class="btn btn-danger" :disabled="busy" @click="emit('confirm', keepPinned, keepFavorites)">
        <Trash2 class="size-3.5" />
        {{ t('settings.storage.clearConfirm') }}
      </button>
    </template>
  </Modal>
</template>
