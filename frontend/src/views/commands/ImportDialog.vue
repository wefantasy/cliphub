<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { FileUp, Upload } from 'lucide-vue-next'
import { errorMessage } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useUiStore } from '@/stores/ui'
import Modal from '@/components/ui/Modal.vue'

/** Imports a bundle produced by Export (CommandService.ImportCommandsJSON upserts by id). */
const open = defineModel<boolean>('open', { default: false })
const { t } = useI18n()
const store = useCommandsStore()
const ui = useUiStore()

const raw = ref('')
const fileName = ref('')
const error = ref('')
const importing = ref(false)
const fileInput = ref<HTMLInputElement | null>(null)

watch(open, (v) => {
  if (!v) return
  raw.value = ''
  fileName.value = ''
  error.value = ''
})

async function onFile(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  try {
    raw.value = await file.text()
    fileName.value = file.name
    error.value = ''
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    if (fileInput.value) fileInput.value.value = ''
  }
}

async function submit() {
  const text = raw.value.trim()
  if (!text) return
  try {
    const parsed = JSON.parse(text)
    if (!parsed || typeof parsed !== 'object' || !(Array.isArray(parsed.commands) || Array.isArray(parsed.folders))) {
      error.value = t('commands.import.invalidBundle')
      return
    }
  } catch (e) {
    error.value = t('commands.import.invalidJson', { message: errorMessage(e) })
    return
  }
  importing.value = true
  try {
    const n = await store.importJSON(text)
    ui.success(t('commands.import.done', { n }, n))
    open.value = false
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    importing.value = false
  }
}
</script>

<template>
  <Modal v-model:open="open" size="lg" :title="t('commands.import.title')">
    <div class="flex flex-col gap-3">
      <p class="hint">{{ t('commands.import.hint') }}</p>
      <div class="flex items-center gap-2">
        <button type="button" class="btn btn-sm" @click="fileInput?.click()">
          <FileUp class="size-3.5" />{{ t('commands.import.chooseFile') }}
        </button>
        <span class="truncate text-xs text-muted">{{ fileName || t('commands.import.orPaste') }}</span>
        <input ref="fileInput" type="file" accept=".json,application/json" class="hidden" @change="onFile" />
      </div>
      <textarea
        v-model="raw"
        rows="12"
        spellcheck="false"
        class="input code resize-none"
        :class="error ? 'border-danger' : ''"
        :placeholder="t('commands.import.placeholder')"
        @input="error = ''"
      />
      <p v-if="error" class="selectable text-xs text-danger">{{ error }}</p>
    </div>
    <template #footer>
      <button class="btn" @click="open = false">{{ t('common.actions.cancel') }}</button>
      <button class="btn btn-primary" :disabled="!raw.trim() || importing" @click="submit">
        <Upload class="size-3.5" />{{ t('common.actions.import') }}
      </button>
    </template>
  </Modal>
</template>
