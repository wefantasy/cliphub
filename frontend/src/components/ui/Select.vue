<script lang="ts">
import type { Component } from 'vue'

export interface SelectOption<T extends string | number = string> {
  value: T
  label: string
  /** Subtle right-aligned text in dropdown rows (e.g. item count). */
  meta?: string | number
  /** Optional leading icon in dropdown rows. */
  icon?: Component
  disabled?: boolean
}

export interface SelectGroup<T extends string | number = string> {
  label?: string
  options: SelectOption<T>[]
}
</script>

<script setup lang="ts" generic="T extends string | number = string">
import { computed, nextTick, onBeforeUnmount, onDeactivated, ref } from 'vue'
import { Check, ChevronDown } from 'lucide-vue-next'

defineOptions({ inheritAttrs: false })

const props = withDefaults(
  defineProps<{
    options?: SelectOption<T>[]
    groups?: SelectGroup<T>[]
    id?: string
    size?: 'sm' | 'md'
    icon?: Component
    placeholder?: string
    active?: boolean
    invalid?: boolean
    disabled?: boolean
    autofocus?: boolean
    align?: 'start' | 'end'
    minMenuWidth?: number
    title?: string
  }>(),
  {
    size: 'md',
    active: false,
    invalid: false,
    disabled: false,
    autofocus: false,
    align: 'start',
    minMenuWidth: 144,
  },
)

const model = defineModel<T>({ required: true })

interface SectionView {
  label?: string
  items: { option: SelectOption<T>; flatIndex: number }[]
}

const sections = computed<SectionView[]>(() => {
  const result: SectionView[] = []
  let idx = 0
  if (props.options?.length) {
    result.push({
      items: props.options.map((option) => ({ option, flatIndex: idx++ })),
    })
  }
  for (const g of props.groups ?? []) {
    if (!g.options.length) continue
    result.push({
      label: g.label,
      items: g.options.map((option) => ({ option, flatIndex: idx++ })),
    })
  }
  return result
})

const flatOptions = computed<SelectOption<T>[]>(() =>
  sections.value.flatMap((s) => s.items.map((item) => item.option)),
)

const selectedOption = computed(() => flatOptions.value.find((o) => o.value === model.value))

const open = ref(false)
const dropUp = ref(false)
const highlighted = ref(-1)
const trigger = ref<HTMLButtonElement | null>(null)
const panel = ref<HTMLElement | null>(null)
const pos = ref<Record<string, string>>({})

const GAP = 6
const MARGIN = 8

function place() {
  const r = trigger.value?.getBoundingClientRect()
  if (!r) return
  const vw = window.innerWidth
  const vh = window.innerHeight
  const below = vh - r.bottom - GAP - MARGIN
  const above = r.top - GAP - MARGIN
  const openUp = below < 200 && above > below
  dropUp.value = openUp

  const minW = Math.min(Math.max(r.width, props.minMenuWidth), vw - MARGIN * 2)
  const maxW = Math.min(320, vw - MARGIN * 2)
  const style: Record<string, string> = {
    minWidth: `${minW}px`,
    maxWidth: `${maxW}px`,
    maxHeight: `${Math.max(120, Math.min(320, openUp ? above : below))}px`,
  }
  if (openUp) {
    style.bottom = `${vh - r.top + GAP}px`
  } else {
    style.top = `${r.bottom + GAP}px`
  }
  if (props.align === 'end') {
    style.right = `${Math.max(MARGIN, vw - r.right)}px`
  } else {
    style.left = `${Math.max(MARGIN, Math.min(r.left, vw - minW - MARGIN))}px`
  }
  pos.value = style
}

function initialHighlight(): number {
  const selectedIdx = flatOptions.value.findIndex((o) => o.value === model.value && !o.disabled)
  if (selectedIdx >= 0) return selectedIdx
  return flatOptions.value.findIndex((o) => !o.disabled)
}

function scrollHighlightedIntoView() {
  if (highlighted.value < 0) return
  panel.value
    ?.querySelector<HTMLElement>(`[data-select-index="${highlighted.value}"]`)
    ?.scrollIntoView({ block: 'nearest' })
}

function onOutside(e: MouseEvent) {
  const target = e.target as Node | null
  if (!target) return
  if (panel.value?.contains(target) || trigger.value?.contains(target)) return
  close(false)
}

function onScroll(e: Event) {
  if (panel.value && e.target instanceof Node && panel.value.contains(e.target)) return
  close(false)
}

function onWindowClose() {
  close(false)
}

function moveHighlight(delta: 1 | -1) {
  const opts = flatOptions.value
  const len = opts.length
  if (!len) return
  let next = highlighted.value
  for (let step = 0; step < len; step++) {
    next = next < 0 ? (delta > 0 ? 0 : len - 1) : (next + delta + len) % len
    if (!opts[next]?.disabled) {
      highlighted.value = next
      scrollHighlightedIntoView()
      return
    }
  }
}

function jumpHighlight(fromEnd: boolean) {
  const opts = flatOptions.value
  const start = fromEnd ? opts.length - 1 : 0
  const step = fromEnd ? -1 : 1
  for (let i = start; i >= 0 && i < opts.length; i += step) {
    if (!opts[i]?.disabled) {
      highlighted.value = i
      scrollHighlightedIntoView()
      return
    }
  }
}

function onOpenKeydown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    close(true)
    return
  }
  if (e.key === 'ArrowDown') {
    e.preventDefault()
    e.stopPropagation()
    moveHighlight(1)
    return
  }
  if (e.key === 'ArrowUp') {
    e.preventDefault()
    e.stopPropagation()
    moveHighlight(-1)
    return
  }
  if (e.key === 'Home') {
    e.preventDefault()
    e.stopPropagation()
    jumpHighlight(false)
    return
  }
  if (e.key === 'End') {
    e.preventDefault()
    e.stopPropagation()
    jumpHighlight(true)
    return
  }
  if (e.key === 'Enter' || e.key === ' ') {
    e.preventDefault()
    e.stopPropagation()
    const opt = flatOptions.value[highlighted.value]
    if (opt && !opt.disabled) choose(opt)
    return
  }
  if (e.key === 'Tab') {
    close(false)
  }
}

async function show() {
  if (props.disabled) return
  place()
  highlighted.value = initialHighlight()
  open.value = true
  document.addEventListener('mousedown', onOutside, true)
  document.addEventListener('keydown', onOpenKeydown, true)
  document.addEventListener('scroll', onScroll, true)
  window.addEventListener('resize', onWindowClose)
  window.addEventListener('blur', onWindowClose)
  await nextTick()
  scrollHighlightedIntoView()
}

function close(returnFocus = false) {
  if (!open.value) return
  open.value = false
  document.removeEventListener('mousedown', onOutside, true)
  document.removeEventListener('keydown', onOpenKeydown, true)
  document.removeEventListener('scroll', onScroll, true)
  window.removeEventListener('resize', onWindowClose)
  window.removeEventListener('blur', onWindowClose)
  if (returnFocus) trigger.value?.focus()
}

function toggle() {
  if (open.value) close(false)
  else show()
}

function onTriggerKeydown(e: KeyboardEvent) {
  if (props.disabled || open.value) return
  if (e.key === 'Enter' || e.key === ' ' || e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    e.stopPropagation()
    show()
  }
}

function choose(opt: SelectOption<T>) {
  if (opt.disabled) return
  model.value = opt.value
  close(true)
}

onDeactivated(() => close(false))
onBeforeUnmount(() => close(false))

defineExpose({
  close: () => close(false),
  focus: () => trigger.value?.focus(),
})
</script>

<template>
  <button
    ref="trigger"
    type="button"
    :id="id"
    :disabled="disabled"
    :autofocus="autofocus"
    :title="title ?? selectedOption?.label"
    role="combobox"
    :aria-expanded="open"
    aria-haspopup="listbox"
    v-bind="$attrs"
    class="select-trigger"
    :class="[
      size === 'sm' ? 'h-7 gap-1.5 px-2.5 text-xs' : 'h-8 gap-2 px-2.5 text-[0.8125rem]',
      open ? 'border-line-strong bg-surface ring-2 ring-accent-soft' : '',
      !open && active ? 'border-line-strong bg-accent-soft/75 font-medium text-fg' : '',
      invalid ? 'border-danger focus-visible:border-danger focus-visible:ring-danger-soft' : '',
    ]"
    @click="toggle"
    @keydown="onTriggerKeydown"
  >
    <component
      :is="icon"
      v-if="icon"
      class="size-3.5 shrink-0 transition-colors"
      :class="active || open ? 'text-fg' : 'text-subtle'"
    />
    <span class="min-w-0 flex-1 truncate text-left" :class="selectedOption ? '' : 'text-subtle'">
      {{ selectedOption?.label ?? placeholder ?? '' }}
    </span>
    <ChevronDown
      class="size-3.5 shrink-0 text-subtle transition-transform duration-150"
      :class="open ? 'rotate-180 text-muted' : ''"
    />
  </button>

  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-150 ease-out"
      leave-active-class="transition duration-100 ease-in"
      :enter-from-class="dropUp ? 'opacity-0 scale-[0.97] translate-y-1' : 'opacity-0 scale-[0.97] -translate-y-1'"
      enter-to-class="opacity-100 scale-100 translate-y-0"
      leave-from-class="opacity-100 scale-100 translate-y-0"
      :leave-to-class="dropUp ? 'opacity-0 scale-[0.97] translate-y-1' : 'opacity-0 scale-[0.97] -translate-y-1'"
    >
      <div
        v-if="open"
        ref="panel"
        role="listbox"
        class="fixed z-[70] overflow-y-auto overscroll-contain rounded-xl border border-line bg-elevated p-1.5 shadow-[var(--shadow-pop)]"
        :class="dropUp ? 'origin-bottom' : 'origin-top'"
        :style="pos"
        @contextmenu.prevent
      >
        <template v-for="(section, sIdx) in sections" :key="sIdx">
          <div v-if="sIdx > 0" class="my-1 h-px bg-line" />
          <div
            v-if="section.label"
            class="select-none px-2.5 pt-1 pb-1 text-[0.6875rem] font-semibold tracking-wide text-subtle"
          >
            {{ section.label }}
          </div>
          <button
            v-for="item in section.items"
            :key="String(item.option.value)"
            type="button"
            role="option"
            tabindex="-1"
            :data-select-index="item.flatIndex"
            :aria-selected="item.option.value === model"
            :disabled="item.option.disabled"
            class="flex w-full items-center gap-2 rounded-lg px-2.5 py-1.5 text-left outline-none transition-colors duration-100"
            :class="[
              size === 'sm' ? 'text-xs' : 'text-[0.8125rem]',
              item.option.disabled
                ? 'cursor-not-allowed opacity-45'
                : highlighted === item.flatIndex
                  ? item.option.value === model
                    ? 'bg-accent-soft font-medium text-fg'
                    : 'bg-hover text-fg'
                  : item.option.value === model
                    ? 'bg-accent-soft/75 font-medium text-fg'
                    : 'text-fg/90',
            ]"
            @mousedown.prevent
            @mouseenter="!item.option.disabled && (highlighted = item.flatIndex)"
            @click="choose(item.option)"
          >
            <component :is="item.option.icon" v-if="item.option.icon" class="size-3.5 shrink-0 text-muted" />
            <span class="min-w-0 flex-1 truncate">{{ item.option.label }}</span>
            <span
              v-if="item.option.meta !== undefined && item.option.meta !== ''"
              class="shrink-0 pl-2 text-[0.6875rem] tabular-nums text-subtle"
            >
              {{ item.option.meta }}
            </span>
            <Check v-if="item.option.value === model" class="size-3.5 shrink-0 text-accent" />
          </button>
        </template>
      </div>
    </Transition>
  </Teleport>
</template>
