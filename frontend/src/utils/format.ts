import { i18n } from '@/i18n'

const locale = () => i18n.global.locale.value as string

/** "3 min ago" / "3 分钟前"; falls back to a date for anything older than a week. */
export function formatRelative(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return ''
  const ts = new Date(iso).getTime()
  if (Number.isNaN(ts)) return ''
  const diffSec = Math.round((ts - now) / 1000)
  const abs = Math.abs(diffSec)
  if (abs < 45) return i18n.global.t('common.time.justNow')
  const rtf = new Intl.RelativeTimeFormat(locale(), { numeric: 'auto' })
  if (abs < 3600) return rtf.format(Math.round(diffSec / 60), 'minute')
  if (abs < 86400) return rtf.format(Math.round(diffSec / 3600), 'hour')
  if (abs < 86400 * 7) return rtf.format(Math.round(diffSec / 86400), 'day')
  return formatDate(iso)
}

export function formatDate(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return new Intl.DateTimeFormat(locale(), { dateStyle: 'medium' }).format(d)
}

export function formatDateTime(iso: string | null | undefined): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'medium' }).format(d)
}

export function formatBytes(n: number | null | undefined): string {
  const v = Number(n ?? 0)
  if (v < 1024) return `${v} B`
  const units = ['KB', 'MB', 'GB', 'TB']
  let x = v / 1024
  let i = 0
  while (x >= 1024 && i < units.length - 1) {
    x /= 1024
    i++
  }
  return `${x < 10 ? x.toFixed(1) : Math.round(x)} ${units[i]}`
}

export function formatDuration(ms: number | null | undefined): string {
  const v = Number(ms ?? 0)
  if (v < 1000) return `${v} ms`
  if (v < 60_000) return `${(v / 1000).toFixed(v < 10_000 ? 2 : 1)} s`
  const m = Math.floor(v / 60_000)
  const s = Math.round((v % 60_000) / 1000)
  return `${m}m ${s}s`
}

export function formatNumber(n: number | null | undefined): string {
  return new Intl.NumberFormat(locale()).format(Number(n ?? 0))
}

export function truncate(s: string, max: number): string {
  if (s.length <= max) return s
  return s.slice(0, max - 1) + '…'
}

/** Random id for client-side rows (e.g. new TriggerRule.id). */
export function uid(prefix = ''): string {
  const r = crypto.getRandomValues(new Uint32Array(2))
  return prefix + r[0].toString(36) + r[1].toString(36)
}

export function deepClone<T>(v: T): T {
  return JSON.parse(JSON.stringify(v)) as T
}
