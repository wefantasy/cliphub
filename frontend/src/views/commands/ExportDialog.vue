<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Download } from 'lucide-vue-next'
import { commandApi, errorMessage } from '@/api'
import { useUiStore } from '@/stores/ui'
import Modal from '@/components/ui/Modal.vue'
import Spinner from '@/components/ui/Spinner.vue'

/** Shows CommandService.ExportCommandsJSON output with Copy / Download. */
const open = defineModel<boolean>('open', { default: false })
const { t } = useI18n()
const ui = useUiStore()
const json = ref('')
const loading = ref(false)

watch(open, async (v) => {
  if (!v) return
  json.value = ''
  loading.value = true
  try {
    json.value = await commandApi.exportJSON()
  } catch (e) {
    ui.error(errorMessage(e))
    open.value = false
  } finally {
    loading.value = false
  }
})

async function copy() {
  try {
    await navigator.clipboard.writeText(json.value)
    ui.success(t('common.state.copied'))
  } catch (e) {
    ui.error(errorMessage(e))
  }
}

function download() {
  const url = URL.createObjectURL(new Blob([json.value], { type: 'application/json' }))
  const a = document.createElement('a')
  a.href = url
  a.download = 'cliphub-commands.json'
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
</script>

<template>
  <Modal v-model:open="open" size="lg" :title="t('commands.export.title')">
    <p class="hint mb-2">{{ t('commands.export.hint') }}</p>
    <div v-if="loading" class="flex justify-center py-10"><Spinner /></div>
    <textarea v-else :value="json" readonly rows="16" spellcheck="false" class="input code selectable resize-none" />
    <template #footer>
      <button class="btn" @click="open = false">{{ t('common.actions.close') }}</button>
      <button class="btn" :disabled="!json" @click="copy"><Copy class="size-3.5" />{{ t('common.actions.copy') }}</button>
      <button class="btn btn-primary" :disabled="!json" @click="download"><Download class="size-3.5" />{{ t('common.actions.download') }}</button>
    </template>
  </Modal>
</template>
