<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Plus, X } from 'lucide-vue-next'
import type { HeaderRow } from './commandMeta'

/** Key/value rows for HTTP action headers (converted to Record<string,string> on save). */
const rows = defineModel<HeaderRow[]>({ required: true })
const { t } = useI18n()

function add() {
  rows.value = [...rows.value, { key: '', value: '' }]
}
function removeAt(i: number) {
  rows.value = rows.value.filter((_, idx) => idx !== i)
}
</script>

<template>
  <div class="flex flex-col gap-1.5">
    <div v-for="(row, i) in rows" :key="i" class="flex items-center gap-1.5">
      <input v-model="row.key" class="input input-sm w-2/5 font-mono" :placeholder="t('commands.editor.headerName')" spellcheck="false" />
      <input v-model="row.value" class="input input-sm flex-1 font-mono" :placeholder="t('commands.editor.headerValue')" spellcheck="false" />
      <button type="button" class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('common.actions.remove')" @click="removeAt(i)">
        <X class="size-3.5" />
      </button>
    </div>
    <div>
      <button type="button" class="btn btn-xs" @click="add"><Plus class="size-3" />{{ t('commands.editor.addHeader') }}</button>
    </div>
  </div>
</template>
