import { onScopeDispose, ref, watch, watchEffect } from 'vue'
import { useSettingsStore } from '@/stores/settings'
import { setLocale } from '@/i18n'

const media = typeof window !== 'undefined' ? window.matchMedia('(prefers-color-scheme: dark)') : null
/** Live OS dark-mode flag. */
export const systemDark = ref(media?.matches ?? false)

/** Effective dark flag after resolving "system". */
export const isDark = ref(false)

function cssFontStack(font: string, fallbackVar: string): string {
  const f = font.trim()
  if (!f) return `var(${fallbackVar})`
  // Quote single family names that contain spaces and aren't already a stack.
  const family = f.includes(',') || /^["']/.test(f) ? f : /\s/.test(f) ? `"${f}"` : f
  return `${family}, var(${fallbackVar})`
}

/**
 * Applies the effective appearance (theme, scale, fonts, density, language, platform)
 * to <html>. Call once from App.vue setup.
 */
export function useAppearance() {
  const store = useSettingsStore()
  const root = document.documentElement

  const onMedia = (e: MediaQueryListEvent) => (systemDark.value = e.matches)
  media?.addEventListener('change', onMedia)
  onScopeDispose(() => media?.removeEventListener('change', onMedia))

  watchEffect(() => {
    const a = store.effectiveAppearance
    const dark = a.theme === 'dark' || (a.theme === 'system' && systemDark.value)
    isDark.value = dark
    root.classList.toggle('dark', dark)

    const scale = Math.min(150, Math.max(80, Number(a.uiScale) || 100))
    root.style.fontSize = `${(16 * scale) / 100}px`
    const fontSize = Math.min(24, Math.max(10, Number(a.fontSize) || 14))
    root.style.setProperty('--content-font-size', `${fontSize}px`)
    root.style.setProperty('--font-ui', cssFontStack(a.uiFont ?? '', '--font-ui-default'))
    root.style.setProperty('--font-code', cssFontStack(a.monoFont ?? '', '--font-code-default'))

    if (a.compactMode) root.setAttribute('data-compact', '')
    else root.removeAttribute('data-compact')
  })

  watch(
    () => store.effectiveAppearance.language,
    (lang) => setLocale(lang || 'en'),
    { immediate: true },
  )

  watch(
    () => store.platform.os,
    (os) => root.setAttribute('data-platform', os === 'darwin' ? 'mac' : os),
    { immediate: true },
  )
}
