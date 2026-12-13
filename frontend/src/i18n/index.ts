import { createI18n } from 'vue-i18n'
import en from './locales/en'
import zhCN from './locales/zh-CN'

export type Locale = 'en' | 'zh-CN'

export const LOCALES: { code: Locale; label: string }[] = [
  { code: 'en', label: 'English' },
  { code: 'zh-CN', label: '简体中文' },
]

/** Maps any persisted / browser language tag to a supported locale. */
export function normalizeLocale(lang: string | undefined | null): Locale {
  const l = (lang ?? '').trim().toLowerCase()
  if (l.startsWith('zh')) return 'zh-CN'
  return 'en'
}

export const i18n = createI18n({
  legacy: false,
  locale: 'en' as Locale,
  fallbackLocale: 'en' as Locale,
  messages: { en, 'zh-CN': zhCN },
  missingWarn: false,
  fallbackWarn: false,
})

export function setLocale(lang: string) {
  const loc = normalizeLocale(lang)
  i18n.global.locale.value = loc
  document.documentElement.lang = loc
}
