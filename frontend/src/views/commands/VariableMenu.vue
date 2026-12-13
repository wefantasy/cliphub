<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Braces } from 'lucide-vue-next'
import PopoverMenu from './PopoverMenu.vue'
import { TEMPLATE_VARIABLE_GROUPS } from './commandMeta'

/** "Insert variable" dropdown listing template placeholders grouped by category. */
const emit = defineEmits<{ insert: [token: string] }>()
const { t } = useI18n()
const filter = ref('')

const groups = computed(() => {
  const q = filter.value.trim().toLowerCase()
  return TEMPLATE_VARIABLE_GROUPS.map((g) => ({
    ...g,
    items: g.items.filter(
      (it) => !q || it.token.toLowerCase().includes(q) || t('commands.vars.items.' + it.id).toLowerCase().includes(q),
    ),
  })).filter((g) => g.items.length)
})

function pick(token: string, close: () => void) {
  emit('insert', token)
  filter.value = ''
  close()
}
</script>

<template>
  <PopoverMenu align="end" width="20rem">
    <template #trigger="{ toggle, open }">
      <button
        type="button"
        class="btn btn-xs btn-ghost text-accent"
        :class="open ? 'bg-accent-soft' : ''"
        :title="t('commands.vars.insert')"
        @mousedown.prevent
        @click="toggle"
      >
        <Braces class="size-3.5" />{{ t('commands.vars.insert') }}
      </button>
    </template>
    <template #default="{ close }">
      <input
        v-model="filter"
        class="input input-sm mb-1"
        :placeholder="t('commands.vars.filter')"
        @keydown.enter.prevent="groups[0] && pick(groups[0].items[0].token, close)"
      />
      <div v-for="g in groups" :key="g.id" class="py-0.5">
        <div class="panel-title px-2 py-1">{{ t('commands.vars.groups.' + g.id) }}</div>
        <button
          v-for="it in g.items"
          :key="it.id"
          type="button"
          data-menu-item
          class="flex w-full flex-col items-start rounded-md px-2 py-1 text-left hover:bg-hover focus:bg-hover focus:outline-none"
          @click="pick(it.token, close)"
        >
          <span class="font-mono text-xs text-accent">{{ it.token }}</span>
          <span class="text-[0.6875rem] text-muted">{{ t('commands.vars.items.' + it.id) }}</span>
        </button>
      </div>
      <p v-if="!groups.length" class="px-2 py-3 text-center text-xs text-subtle">{{ t('commands.vars.noMatch') }}</p>
    </template>
  </PopoverMenu>
</template>
