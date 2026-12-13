<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { CircleAlert, TriangleAlert, Plus } from 'lucide-vue-next'
import type { AppSettings } from '@/api'
import { useAppStore } from '@/stores/app'
import { useSettingsStore } from '@/stores/settings'
import Toggle from '@/components/ui/Toggle.vue'
import TagInput from '@/components/ui/TagInput.vue'
import SettingsCard from './SettingsCard.vue'
import SettingsRow from './SettingsRow.vue'
import NumberField from './NumberField.vue'

const props = defineProps<{ draft: AppSettings }>()
const { t } = useI18n()
const app = useAppStore()
const settingsStore = useSettingsStore()

/**
 * Ignored apps are matched case-insensitively and exactly against the source app identifier
 * or name (internal/clipboard/service.go isIgnoredApp). Identifiers come from the platform layer.
 */
const IGNORED_APP_FORMATS: { os: string; label: string; key: string; examples: string[] }[] = [
  { os: 'darwin', label: 'macOS', key: 'settings.privacy.ignoredAppsMac', examples: ['com.1password.1password', 'Keychain Access'] },
  { os: 'windows', label: 'Windows', key: 'settings.privacy.ignoredAppsWindows', examples: ['keepassxc.exe', 'KeePassXC'] },
  { os: 'linux', label: 'Linux', key: 'settings.privacy.ignoredAppsLinux', examples: ['org.keepassxc.KeePassXC', 'keepassxc'] },
]
const ignoredAppFormats = computed(() => {
  const os = settingsStore.platform.os
  return [...IGNORED_APP_FORMATS].sort((a, b) => Number(b.os === os) - Number(a.os === os))
})

const PATTERN_EXAMPLES = ['(?i)password', '\\b(?:\\d[ -]?){13,16}\\b', 'AKIA[0-9A-Z]{16}', '-----BEGIN [A-Z ]*PRIVATE KEY-----']

type PatternProblem = 'invalid' | 'unsupported'

/**
 * Approximates Go RE2 validation in the browser: Go-only syntax (leading flag groups, (?P<name>)) is
 * translated before testing with RegExp, and JS-only constructs RE2 rejects (lookaround,
 * backreferences) are flagged. The backend silently ignores patterns that fail to compile.
 */
function checkPattern(p: string): PatternProblem | null {
  if (/\(\?<?[=!]/.test(p) || /\\[1-9]/.test(p) || /\\k</.test(p)) return 'unsupported'
  let js = p.replace(/\(\?P</g, '(?<')
  let flags = ''
  const lead = /^\(\?([imsU]+)\)/.exec(js)
  if (lead) {
    js = js.slice(lead[0].length)
    if (lead[1].includes('i')) flags += 'i'
    if (lead[1].includes('m')) flags += 'm'
    if (lead[1].includes('s')) flags += 's'
  }
  js = js.replace(/\(\?[imsU]+:/g, '(?:')
  try {
    new RegExp(js, flags)
    return null
  } catch {
    return 'invalid'
  }
}

const patternProblems = computed(() =>
  (props.draft.privacy.sensitivePatterns ?? [])
    .map((pattern) => ({ pattern, problem: checkPattern(pattern) }))
    .filter((x): x is { pattern: string; problem: PatternProblem } => x.problem !== null),
)

function addExample(p: string) {
  const list = props.draft.privacy.sensitivePatterns ?? []
  if (!list.includes(p)) props.draft.privacy.sensitivePatterns = [...list, p]
}
</script>

<template>
  <div class="space-y-6">
    <SettingsCard :title="t('settings.privacy.incognitoTitle')">
      <SettingsRow :label="t('common.incognito.label')" :hint="t('settings.privacy.incognitoHint')">
        <span class="text-xs font-medium" :class="app.incognito ? 'text-warning' : 'text-subtle'">
          {{ app.incognito ? t('common.state.enabled') : t('common.state.disabled') }}
        </span>
        <Toggle :model-value="app.incognito" :label="t('common.incognito.label')" @update:model-value="app.toggleIncognito()" />
      </SettingsRow>
      <SettingsRow :label="t('settings.privacy.incognitoTimeout')" :hint="t('settings.privacy.incognitoTimeoutHint')">
        <NumberField v-model="draft.privacy.incognitoTimeoutMinutes" :min="0" :max="1440" :suffix="t('settings.units.minutes')" />
      </SettingsRow>
    </SettingsCard>

    <SettingsCard :title="t('settings.privacy.filtersTitle')">
      <SettingsRow :label="t('settings.privacy.ignoreConcealed')" :hint="t('settings.privacy.ignoreConcealedHint')">
        <Toggle v-model="draft.privacy.ignoreConcealedTypes" :label="t('settings.privacy.ignoreConcealed')" />
      </SettingsRow>
      <SettingsRow stacked :label="t('settings.privacy.ignoredApps')" :hint="t('settings.privacy.ignoredAppsHint')">
        <TagInput v-model="draft.privacy.ignoredApps" mono :placeholder="t('settings.privacy.ignoredAppsPlaceholder')" />
        <ul class="mt-2 space-y-1">
          <li v-for="f in ignoredAppFormats" :key="f.os" class="flex flex-wrap items-baseline gap-x-1.5 gap-y-0.5 text-xs text-subtle">
            <span class="font-medium" :class="f.os === settingsStore.platform.os ? 'text-fg' : 'text-muted'">{{ f.label }}</span>
            <span>{{ t(f.key) }}</span>
            <code v-for="ex in f.examples" :key="ex" class="selectable rounded bg-hover px-1 font-mono text-[0.6875rem] text-muted">{{ ex }}</code>
          </li>
        </ul>
      </SettingsRow>
      <SettingsRow stacked :label="t('settings.privacy.sensitivePatterns')" :hint="t('settings.privacy.sensitivePatternsHint')">
        <TagInput v-model="draft.privacy.sensitivePatterns" mono allow-comma :placeholder="t('settings.privacy.sensitivePatternsPlaceholder')" />
        <ul v-if="patternProblems.length" class="mt-2 space-y-1">
          <li
            v-for="p in patternProblems"
            :key="p.pattern"
            class="flex items-center gap-1.5 text-xs"
            :class="p.problem === 'invalid' ? 'text-danger' : 'text-warning'"
          >
            <component :is="p.problem === 'invalid' ? CircleAlert : TriangleAlert" class="size-3.5 shrink-0" />
            <code class="selectable truncate font-mono">{{ p.pattern }}</code>
            <span class="shrink-0">— {{ t(`settings.privacy.pattern_${p.problem}`) }}</span>
          </li>
        </ul>
        <div class="mt-2 flex flex-wrap items-center gap-1.5">
          <span class="text-xs text-subtle">{{ t('settings.privacy.patternExamples') }}</span>
          <button
            v-for="ex in PATTERN_EXAMPLES"
            :key="ex"
            type="button"
            class="inline-flex h-6 items-center gap-1 rounded bg-hover px-1.5 font-mono text-[0.6875rem] text-muted hover:bg-active hover:text-fg"
            :title="t('settings.privacy.addPattern')"
            @click="addExample(ex)"
          >
            <Plus class="size-3" />{{ ex }}
          </button>
        </div>
      </SettingsRow>
    </SettingsCard>

    <SettingsCard :title="t('settings.privacy.exitTitle')">
      <SettingsRow :label="t('settings.privacy.clearOnExit')" :hint="t('settings.privacy.clearOnExitHint')">
        <Toggle v-model="draft.privacy.clearOnExit" :label="t('settings.privacy.clearOnExit')" />
      </SettingsRow>
    </SettingsCard>
  </div>
</template>
