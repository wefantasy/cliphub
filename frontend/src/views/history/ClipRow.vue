<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Pin, Star, Trash2 } from 'lucide-vue-next'
import type { ClipboardItem } from '@/api'
import { useHistoryStore } from '@/stores/history'
import { useSettingsStore } from '@/stores/settings'
import { formatRelative } from '@/utils/format'
import { CHECKERBOARD_STYLE, isMonoKind, itemIcon, itemText, parseColor } from './clipMeta'

const props = defineProps<{ item: ClipboardItem; active: boolean; selected: boolean }>()
const emit = defineEmits<{
  select: [e: MouseEvent]
  open: []
  contextmenu: [e: MouseEvent]
  pin: []
  favorite: []
  copy: []
  delete: []
}>()

const { t } = useI18n()
const history = useHistoryStore()
const settings = useSettingsStore()

const root = ref<HTMLElement | null>(null)
const icon = computed(() => itemIcon(props.item))
const color = computed(() => (props.item.contentKind === 'color' ? parseColor(itemText(props.item)) : null))
const thumb = computed(() => history.thumbnails.get(props.item.id) ?? '')
const hasPreview = computed(() => history.hasPreview(props.item))
const files = computed(() => props.item.files ?? [])
const previewText = computed(() => itemText(props.item).slice(0, 400))
const relative = computed(() => formatRelative(props.item.updatedAt || props.item.createdAt, history.now))
const isCurrent = computed(() => !!history.currentHash && props.item.contentHash === history.currentHash)

// Thumbnails are fetched only once the row scrolls into view.
let observer: IntersectionObserver | null = null
onMounted(() => {
  if (!history.hasPreview(props.item) || !root.value) return
  observer = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting)) {
      history.ensureThumbnail(props.item)
      observer?.disconnect()
      observer = null
    }
  })
  observer.observe(root.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
  <div
    ref="root"
    :data-id="item.id"
    class="group relative flex cursor-default items-center gap-2.5 rounded-lg px-2.5 py-2 compact:gap-2 compact:py-1"
    :class="[
      active ? 'bg-accent-soft' : selected ? 'bg-active' : 'hover:bg-hover',
      selected ? 'ring-1 ring-inset ring-accent' : '',
    ]"
    @mousedown="(e) => e.button === 0 && e.preventDefault()"
    @click="emit('select', $event)"
    @dblclick="emit('open')"
    @contextmenu.prevent="emit('contextmenu', $event)"
  >
    <!-- Leading visual -->
    <div
      v-if="hasPreview"
      class="flex size-10 shrink-0 items-center justify-center overflow-hidden rounded-md border border-line compact:size-8"
      :style="CHECKERBOARD_STYLE"
    >
      <img v-if="thumb" :src="thumb" alt="" class="size-full object-cover" draggable="false" />
      <component :is="icon" v-else class="size-4 text-subtle" />
    </div>
    <div
      v-else-if="color"
      class="size-5 shrink-0 rounded-md border border-line-strong"
      :style="{ background: color.css }"
    />
    <div
      v-else
      class="flex size-5 shrink-0 items-center justify-center rounded-md"
      :class="active ? 'text-accent' : 'text-subtle'"
    >
      <component :is="icon" class="size-4" />
    </div>

    <!-- Body -->
    <div class="min-w-0 flex-1">
      <template v-if="hasPreview">
        <p class="truncate text-[0.8125rem] text-fg">
          {{ item.contentType === 'image' ? t('common.contentType.image') : itemText(item) }}
          <span v-if="item.imageWidth && item.imageHeight" class="text-muted">
            · {{ item.imageWidth }}×{{ item.imageHeight }}
          </span>
          <span v-if="item.imageFormat" class="text-subtle uppercase"> · {{ item.imageFormat }}</span>
        </p>
      </template>
      <template v-else-if="item.contentType === 'files' && files.length">
        <p class="truncate text-[0.8125rem] text-fg">
          {{ files[0].name }}
          <span v-if="files.length > 1" class="text-muted">{{ t('history.row.moreFiles', { n: files.length - 1 }) }}</span>
        </p>
      </template>
      <p
        v-else
        class="content-text line-clamp-2 break-all whitespace-pre-line text-fg compact:line-clamp-1"
        :class="isMonoKind(item.contentKind) ? 'code' : ''"
      >{{ previewText }}</p>

      <div class="mt-0.5 flex items-center gap-1.5 text-[0.6875rem] text-subtle compact:mt-0">
        <span
          v-if="isCurrent"
          class="inline-flex size-3 shrink-0 items-center justify-center"
          :title="t('history.row.currentClipboard')"
          :aria-label="t('history.row.currentClipboard')"
        >
          <span class="size-1.5 rounded-full bg-success ring-2 ring-success/20" />
        </span>
        <span v-if="settings.appearance.showSourceApp && item.sourceAppName" class="max-w-[50%] truncate">
          {{ item.sourceAppName }}
        </span>
        <span v-if="settings.appearance.showSourceApp && item.sourceAppName">·</span>
        <span class="shrink-0">{{ relative }}</span>
        <Pin v-if="item.pinned" class="size-3 shrink-0 text-accent" />
        <Star v-if="item.favorite" class="size-3 shrink-0 fill-current text-warning" />
      </div>
    </div>

    <!-- Hover actions -->
    <div
      class="absolute top-1.5 right-1.5 hidden items-center gap-0.5 rounded-md border border-line bg-elevated p-0.5 shadow-sm group-hover:flex"
      @click.stop
      @dblclick.stop
    >
      <button
        type="button"
        tabindex="-1"
        class="btn btn-ghost btn-icon btn-xs"
        :class="item.pinned ? 'text-accent' : 'text-muted'"
        :title="item.pinned ? t('history.actions.unpin') : t('history.actions.pin')"
        @click="emit('pin')"
      >
        <Pin class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        class="btn btn-ghost btn-icon btn-xs"
        :class="item.favorite ? 'text-warning' : 'text-muted'"
        :title="item.favorite ? t('history.actions.unfavorite') : t('history.actions.favorite')"
        @click="emit('favorite')"
      >
        <Star class="size-3.5" :class="item.favorite ? 'fill-current' : ''" />
      </button>
      <button type="button" tabindex="-1" class="btn btn-ghost btn-icon btn-xs text-muted" :title="t('history.actions.copy')" @click="emit('copy')">
        <Copy class="size-3.5" />
      </button>
      <button
        type="button"
        tabindex="-1"
        class="btn btn-ghost btn-icon btn-xs text-muted hover:text-danger"
        :title="t('history.actions.delete')"
        @click="emit('delete')"
      >
        <Trash2 class="size-3.5" />
      </button>
    </div>
  </div>
</template>
