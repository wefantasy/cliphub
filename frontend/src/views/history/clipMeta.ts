import type { Component } from 'vue'
import {
  AtSign,
  Braces,
  Code,
  FileCode,
  FileText,
  Files,
  FolderOpen,
  Globe,
  Image,
  Link,
  Palette,
  Phone,
  ScrollText,
  Type,
} from 'lucide-vue-next'
import type { ClipboardItem, ContentKind } from '@/api'

const KIND_ICONS: Record<ContentKind, Component> = {
  plain: Type,
  url: Link,
  color: Palette,
  json: Braces,
  code: Code,
  email: AtSign,
  path: FolderOpen,
  image_path: Image,
  markdown: ScrollText,
  xml: FileCode,
  phone: Phone,
}

/** Lucide icon for a row / badge: content type first (image, files, html, rtf), then text kind. */
export function itemIcon(item: ClipboardItem): Component {
  switch (item.contentType) {
    case 'image':
      return Image
    case 'files':
      return Files
    case 'html':
      return item.contentKind === 'plain' ? Globe : KIND_ICONS[item.contentKind] ?? Globe
    case 'rtf':
      return FileText
    default:
      return KIND_ICONS[item.contentKind] ?? Type
  }
}

/** Kinds rendered with the user's monospace code font. */
export function isMonoKind(kind: ContentKind): boolean {
  return kind === 'code' || kind === 'json' || kind === 'xml' || kind === 'path' || kind === 'image_path'
}

/** Plain text of an item as shown in previews and the detail pane. */
export function itemText(item: ClipboardItem): string {
  return item.textContent || item.preview || ''
}

export interface ParsedColor {
  /** Normalized CSS color usable as a background. */
  css: string
  hex: string
  rgb: string
}

let colorCtx: CanvasRenderingContext2D | null | undefined

/** Normalizes any CSS color string (hex / rgb() / hsl()) to hex + rgb; null when invalid. */
export function parseColor(raw: string): ParsedColor | null {
  const value = raw.trim()
  if (!value || !CSS.supports('color', value)) return null
  if (colorCtx === undefined) colorCtx = document.createElement('canvas').getContext('2d')
  if (!colorCtx) return { css: value, hex: value, rgb: value }
  // The canvas serializes opaque colors as "#rrggbb" and translucent ones as "rgba(r, g, b, a)".
  colorCtx.fillStyle = '#000000'
  colorCtx.fillStyle = value
  const normalized = String(colorCtx.fillStyle)
  if (normalized.startsWith('#')) {
    const n = parseInt(normalized.slice(1), 16)
    const rgb = `rgb(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255})`
    return { css: value, hex: normalized.toUpperCase(), rgb }
  }
  const m = normalized.match(/rgba?\(\s*(\d+),\s*(\d+),\s*(\d+)(?:,\s*([\d.]+))?\)/)
  if (!m) return { css: value, hex: value, rgb: normalized }
  const [r, g, b] = [m[1], m[2], m[3]].map(Number)
  const alpha = m[4] === undefined ? 1 : Number(m[4])
  const hex2 = (v: number) => v.toString(16).padStart(2, '0')
  const hex = `#${hex2(r)}${hex2(g)}${hex2(b)}${alpha < 1 ? hex2(Math.round(alpha * 255)) : ''}`.toUpperCase()
  return { css: value, hex, rgb: alpha < 1 ? `rgba(${r}, ${g}, ${b}, ${alpha})` : `rgb(${r}, ${g}, ${b})` }
}

/** Pretty-printed JSON, or null when the text is not valid JSON. */
export function prettyJSON(text: string): string | null {
  try {
    return JSON.stringify(JSON.parse(text), null, 2)
  } catch {
    return null
  }
}

/** Checkerboard background for transparent images (theme tokens only). */
export const CHECKERBOARD_STYLE = {
  background: 'repeating-conic-gradient(var(--c-active) 0% 25%, transparent 0% 50%) 50% / 16px 16px',
}
