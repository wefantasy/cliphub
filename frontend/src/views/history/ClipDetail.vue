<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Browser } from '@wailsio/runtime'
import { ClipboardPaste, Copy, ExternalLink, File, Folder, Layers, Pin, Star, Trash2, Type } from 'lucide-vue-next'
import { errorMessage, type ClipboardItem } from '@/api'
import { useHistoryStore } from '@/stores/history'
import { useUiStore } from '@/stores/ui'
import Segmented from '@/components/ui/Segmented.vue'
import Spinner from '@/components/ui/Spinner.vue'
import { formatBytes, formatDateTime, formatNumber, formatRelative } from '@/utils/format'
import { CHECKERBOARD_STYLE, isMonoKind, itemIcon, itemText, parseColor, prettyJSON } from './clipMeta'
import { useClipActions } from './useClipActions'

const props = defineProps<{ item: ClipboardItem }>()

const { t } = useI18n()
const history = useHistoryStore()
const ui = useUiStore()
const actions = useClipActions()

type RichMode = 'rendered' | 'source'
const richMode = ref<RichMode>('rendered')
const richModes = computed(() => [
  { value: 'rendered' as const, label: t('history.detail.rendered') },
  { value: 'source' as const, label: t('history.detail.source') },
])

const icon = computed(() => itemIcon(props.item))
const text = computed(() => itemText(props.item))
const json = computed(() => (props.item.contentKind === 'json' ? prettyJSON(text.value) : null))
const color = computed(() => (props.item.contentKind === 'color' ? parseColor(text.value) : null))
const url = computed(() => (props.item.contentKind === 'url' ? text.value.trim() : ''))
const files = computed(() => props.item.files ?? [])
const fullImage = computed(() => history.fullImages.get(props.item.id))
/** A stored image, or a text item / single file that points at a local image file. */
const showImage = computed(() => history.hasPreview(props.item))
const isCurrent = computed(() => !!history.currentHash && props.item.contentHash === history.currentHash)
const imagePathCaption = computed(() => {
  if (props.item.contentKind === 'image_path' && props.item.textContent) return props.item.textContent
  if (props.item.files?.length === 1 && props.item.files[0].path) return props.item.files[0].path
  return ''
})
const isTextual = computed(() => props.item.contentType === 'text')

/** Sandboxed HTML preview: no scripts, no remote resources (blocks tracking pixels), theme-aware defaults. */
const htmlDoc = computed(() => {
  const head =
    `<meta charset="utf-8">` +
    `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:">` +
    `<style>html{color-scheme:light dark}body{margin:12px;font-family:system-ui,sans-serif;font-size:14px;overflow-wrap:anywhere}img{max-width:100%;height:auto}</style>`
  return head + (props.item.htmlContent ?? '')
})

watch(
  () => props.item.id,
  () => {
    richMode.value = 'rendered'
    if (history.hasPreview(props.item)) history.ensureFullImage(props.item)
  },
  { immediate: true },
)

async function openUrl() {
  try {
    await Browser.OpenURL(url.value)
  } catch (e) {
    ui.error(errorMessage(e))
  }
}

const meta = computed(() => {
  const it = props.item
  const rows: { label: string; value: string }[] = [{ label: t('history.detail.created'), value: formatDateTime(it.createdAt) }]
  const source = [it.sourceAppName || it.sourceApp, it.sourceTitle].filter(Boolean).join(' — ')
  if (source) rows.push({ label: t('history.detail.sourceApp'), value: source })
  rows.push({ label: t('history.detail.size'), value: formatBytes(it.byteSize) })
  if (it.contentType === 'image' && it.imageWidth && it.imageHeight) {
    rows.push({ label: t('history.detail.dimensions'), value: `${it.imageWidth} × ${it.imageHeight}` })
  } else if (it.contentType !== 'files' && it.charCount > 0) {
    rows.push({
      label: t('history.detail.content'),
      value: `${t('common.units.chars', { n: formatNumber(it.charCount) }, it.charCount)} · ${t('common.units.lines', { n: formatNumber(it.lineCount) }, it.lineCount)}`,
    })
  }
  rows.push({ label: t('history.detail.useCount'), value: t('history.detail.useCountValue', { n: it.useCount }, it.useCount) })
  rows.push({
    label: t('history.detail.lastUsed'),
    value: it.lastUsedAt ? formatRelative(it.lastUsedAt, history.now) : t('history.detail.never'),
  })
  return rows
})
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col">
    <!-- Header -->
    <header class="flex shrink-0 flex-wrap items-center gap-1.5 border-b border-line px-3 py-2">
      <span class="badge badge-accent">
        <component :is="icon" class="size-3" />
        {{ t('common.contentType.' + item.contentType) }}
      </span>
      <span v-if="item.contentKind !== 'plain'" class="badge">{{ t('common.contentKind.' + item.contentKind) }}</span>
      <span
        v-if="isCurrent"
        class="inline-flex size-4 shrink-0 items-center justify-center"
        :title="t('history.row.currentClipboard')"
        :aria-label="t('history.row.currentClipboard')"
      >
        <span class="size-2 rounded-full bg-success ring-2 ring-success/20" />
      </span>
      <div class="ml-auto flex items-center gap-0.5">
        <button class="btn btn-sm btn-primary" :title="t('history.actions.paste')" @click="actions.paste(item)">
          <ClipboardPaste class="size-3.5" />
          {{ t('history.actions.paste') }}
        </button>
        <button
          class="btn btn-ghost btn-icon btn-sm text-muted"
          :title="t('history.actions.pastePlain')"
          @click="actions.paste(item, true)"
        >
          <Type class="size-4" />
        </button>
        <button class="btn btn-ghost btn-icon btn-sm text-muted" :title="t('history.actions.copy')" @click="actions.copy(item)">
          <Copy class="size-4" />
        </button>
        <button
          class="btn btn-ghost btn-icon btn-sm"
          :class="item.pinned ? 'text-accent' : 'text-muted'"
          :title="item.pinned ? t('history.actions.unpin') : t('history.actions.pin')"
          @click="actions.togglePinned(item)"
        >
          <Pin class="size-4" />
        </button>
        <button
          class="btn btn-ghost btn-icon btn-sm"
          :class="item.favorite ? 'text-warning' : 'text-muted'"
          :title="item.favorite ? t('history.actions.unfavorite') : t('history.actions.favorite')"
          @click="actions.toggleFavorite(item)"
        >
          <Star class="size-4" :class="item.favorite ? 'fill-current' : ''" />
        </button>
        <button class="btn btn-ghost btn-icon btn-sm text-muted" :title="t('history.actions.addToStack')" @click="actions.addToStack([item.id])">
          <Layers class="size-4" />
        </button>
        <button class="btn btn-ghost btn-icon btn-sm text-muted hover:text-danger" :title="t('history.actions.delete')" @click="actions.remove(item)">
          <Trash2 class="size-4" />
        </button>
      </div>
    </header>

    <!-- Body -->
    <div class="min-h-0 flex-1 overflow-auto">
      <!-- Image (stored bitmaps and text items that point at a local image file) -->
      <div v-if="showImage" class="flex h-full min-h-40 flex-col gap-2 p-3">
        <div class="flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-lg border border-line" :style="CHECKERBOARD_STYLE">
          <img v-if="fullImage" :src="fullImage" alt="" class="max-h-full max-w-full object-contain" draggable="false" />
          <span v-else-if="fullImage === ''" class="text-xs text-muted">{{ t('history.detail.imageUnavailable') }}</span>
          <Spinner v-else />
        </div>
        <p v-if="imagePathCaption" class="selectable shrink-0 break-all font-mono text-[0.6875rem] text-subtle">
          {{ imagePathCaption }}
        </p>
      </div>

      <!-- Files -->
      <ul v-else-if="item.contentType === 'files'" class="divide-y divide-line p-2">
        <li v-for="f in files" :key="f.path" class="flex items-center gap-2.5 px-1.5 py-2">
          <Folder v-if="f.isDir" class="size-4 shrink-0 text-accent" />
          <File v-else class="size-4 shrink-0 text-subtle" />
          <div class="min-w-0 flex-1">
            <p class="selectable truncate text-[0.8125rem] text-fg">{{ f.name }}</p>
            <p class="selectable truncate font-mono text-[0.6875rem] text-subtle" :title="f.path">{{ f.path }}</p>
          </div>
          <span class="shrink-0 text-[0.6875rem] text-muted">{{ f.isDir ? t('history.detail.folder') : formatBytes(f.size) }}</span>
        </li>
      </ul>

      <!-- HTML -->
      <div v-else-if="item.contentType === 'html'" class="flex h-full min-h-40 flex-col gap-2 p-3">
        <Segmented v-model="richMode" :options="richModes" size="sm" class="self-start" />
        <iframe
          v-if="richMode === 'rendered'"
          sandbox=""
          :srcdoc="htmlDoc"
          :title="t('history.detail.rendered')"
          class="min-h-0 w-full flex-1 rounded-md border border-line"
        />
        <pre v-else class="selectable code min-h-0 flex-1 overflow-auto break-all whitespace-pre-wrap text-fg">{{ item.htmlContent || text }}</pre>
      </div>

      <!-- RTF -->
      <div v-else-if="item.contentType === 'rtf'" class="flex flex-col gap-2 p-3">
        <Segmented v-if="item.rtfContent" v-model="richMode" :options="richModes" size="sm" class="self-start" />
        <pre
          v-if="richMode === 'rendered' || !item.rtfContent"
          class="selectable content-text font-sans break-words whitespace-pre-wrap text-fg"
        >{{ text }}</pre>
        <pre v-else class="selectable code break-all whitespace-pre-wrap text-fg">{{ item.rtfContent }}</pre>
      </div>

      <!-- Text kinds -->
      <div v-else-if="isTextual" class="flex flex-col gap-3 p-3">
        <div v-if="color" class="flex items-center gap-3">
          <div class="size-20 shrink-0 rounded-lg border border-line-strong shadow-sm" :style="{ background: color.css }" />
          <div class="selectable space-y-1 font-mono text-[0.8125rem] text-fg">
            <p v-if="color.css.toUpperCase() !== color.hex">{{ color.css }}</p>
            <p>{{ color.hex }}</p>
            <p class="text-muted">{{ color.rgb }}</p>
          </div>
        </div>
        <button v-if="url" class="btn btn-sm self-start" :title="url" @click="openUrl">
          <ExternalLink class="size-3.5" />
          {{ t('history.actions.openLink') }}
        </button>
        <pre v-if="json" class="selectable code break-all whitespace-pre-wrap text-fg">{{ json }}</pre>
        <pre
          v-else-if="!color"
          class="selectable break-words whitespace-pre-wrap text-fg"
          :class="isMonoKind(item.contentKind) ? 'code break-all' : 'content-text font-sans'"
        >{{ text }}</pre>
      </div>
    </div>

    <!-- Metadata -->
    <dl class="grid shrink-0 grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 border-t border-line px-3 py-2 text-[0.6875rem]">
      <template v-for="row in meta" :key="row.label">
        <dt class="text-subtle">{{ row.label }}</dt>
        <dd class="selectable truncate text-muted" :title="row.value">{{ row.value }}</dd>
      </template>
    </dl>
  </div>
</template>
