<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Folder } from 'lucide-vue-next'
import { errorMessage, type CommandFolder } from '@/api'
import { useCommandsStore } from '@/stores/commands'
import { useUiStore } from '@/stores/ui'
import Modal from '@/components/ui/Modal.vue'
import IconPicker from './IconPicker.vue'
import { FOLDER_COLORS } from './commandMeta'

/** Create (folder = null) or edit a command folder: name, icon, color. */
const props = defineProps<{ folder: CommandFolder | null }>()
const open = defineModel<boolean>('open', { default: false })
const emit = defineEmits<{ saved: [folder: CommandFolder] }>()

const { t } = useI18n()
const store = useCommandsStore()
const ui = useUiStore()

const draft = ref<CommandFolder>(blank())
const saving = ref(false)
const nameError = ref(false)

function blank(): CommandFolder {
  return { id: '', name: '', icon: '', color: '', sortOrder: 0, createdAt: '', updatedAt: '' }
}

watch(open, (v) => {
  if (!v) return
  draft.value = props.folder ? { ...props.folder } : { ...blank(), sortOrder: store.folders.length + 1 }
  nameError.value = false
})

async function save() {
  if (!draft.value.name.trim()) {
    nameError.value = true
    return
  }
  saving.value = true
  try {
    const saved = await store.saveFolder(draft.value)
    emit('saved', saved)
    open.value = false
  } catch (e) {
    ui.error(errorMessage(e))
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Modal v-model:open="open" size="sm" :title="folder ? t('commands.folders.edit') : t('commands.folders.new')">
    <form class="flex flex-col gap-3" @submit.prevent="save">
      <div>
        <label class="label" for="cmd-folder-name">{{ t('commands.folders.name') }}</label>
        <input
          id="cmd-folder-name"
          v-model="draft.name"
          class="input"
          :class="nameError ? 'border-danger' : ''"
          :placeholder="t('commands.folders.namePlaceholder')"
          autofocus
          @input="nameError = false"
        />
        <p v-if="nameError" class="mt-1 text-xs text-danger">{{ t('commands.folders.nameRequired') }}</p>
      </div>
      <div>
        <label class="label" for="cmd-folder-icon">{{ t('commands.folders.icon') }}</label>
        <IconPicker id="cmd-folder-icon" v-model="draft.icon" :fallback="Folder" />
        <p class="hint mt-1">{{ t('commands.iconHint') }}</p>
      </div>
      <div>
        <span class="label">{{ t('commands.folders.color') }}</span>
        <div class="flex flex-wrap items-center gap-1.5">
          <button
            type="button"
            class="flex size-6 items-center justify-center rounded-full border border-line-strong bg-surface text-subtle"
            :title="t('commands.folders.noColor')"
            @click="draft.color = ''"
          >
            <Check v-if="!draft.color" class="size-3.5" />
          </button>
          <button
            v-for="c in FOLDER_COLORS"
            :key="c"
            type="button"
            class="flex size-6 items-center justify-center rounded-full text-on-accent"
            :style="{ backgroundColor: c }"
            :title="c"
            @click="draft.color = c"
          >
            <Check v-if="draft.color === c" class="size-3.5" />
          </button>
          <label
            class="relative flex h-6 cursor-pointer items-center gap-1 rounded-full border border-line px-2 text-xs text-muted hover:bg-hover"
            :title="t('commands.folders.customColor')"
          >
            <span class="size-3 rounded-full border border-line" :style="{ backgroundColor: draft.color || 'transparent' }" />
            {{ t('commands.folders.customColor') }}
            <input v-model="draft.color" type="color" class="absolute inset-0 cursor-pointer opacity-0" />
          </label>
        </div>
      </div>
      <button type="submit" class="hidden" />
    </form>
    <template #footer>
      <button class="btn" @click="open = false">{{ t('common.actions.cancel') }}</button>
      <button class="btn btn-primary" :disabled="saving" @click="save">{{ t('common.actions.save') }}</button>
    </template>
  </Modal>
</template>
