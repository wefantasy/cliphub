<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Type, Code } from 'lucide-vue-next'
import type { AppearanceSettings } from '@/api'
import { formatRelative } from '@/utils/format'

/** Static sample of a history row + code block; the real styling comes from the live appearance preview. */
defineProps<{ appearance: AppearanceSettings }>()
const { t, locale } = useI18n()

const codeSample = ['function greet(name) {', '  return `Hello, ${name}!`', '}'].join('\n')
// Re-evaluated on language change so the relative time follows the previewed locale.
const time = computed(() => {
  void locale.value
  return formatRelative(new Date(Date.now() - 3 * 60_000).toISOString())
})
</script>

<template>
  <div class="card overflow-hidden">
    <div class="border-b border-line px-4 py-2">
      <span class="panel-title">{{ t('settings.appearance.previewTitle') }}</span>
    </div>
    <div class="divide-y divide-line">
      <div class="flex items-start gap-3 bg-accent-soft px-4 py-2.5 compact:py-1.5">
        <div class="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md bg-surface text-accent compact:size-6">
          <Type class="size-3.5" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="content-text truncate text-fg">{{ t('settings.appearance.previewText') }}</p>
          <div class="mt-0.5 flex items-center gap-1.5 text-xs text-subtle compact:mt-0">
            <span class="badge">{{ t('common.contentKind.plain') }}</span>
            <template v-if="appearance.showSourceApp">
              <span>{{ t('settings.appearance.previewSourceApp') }}</span>
              <span>·</span>
            </template>
            <span>{{ time }}</span>
          </div>
        </div>
      </div>
      <div class="flex items-start gap-3 px-4 py-2.5 compact:py-1.5">
        <div class="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-md bg-hover text-muted compact:size-6">
          <Code class="size-3.5" />
        </div>
        <pre class="code min-w-0 flex-1 overflow-x-auto whitespace-pre rounded-md bg-hover px-3 py-2 text-fg">{{ codeSample }}</pre>
      </div>
    </div>
  </div>
</template>
