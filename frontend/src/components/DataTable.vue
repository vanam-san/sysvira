<script setup lang="ts" generic="T">
import { computed, ref, watch } from 'vue'
import {
  FlexRender,
  getCoreRowModel,
  getSortedRowModel,
  useVueTable,
  type ColumnDef,
  type SortingState,
  type VisibilityState,
} from '@tanstack/vue-table'
import { useElementSize, useScroll } from '@vueuse/core'
import { ArrowDown, ArrowUp } from '@lucide/vue'

/** Only visible rows are rendered, so thousands of rows stay smooth. */
const props = defineProps<{
  rows: T[]
  columns: ColumnDef<T, any>[] // eslint-disable-line @typescript-eslint/no-explicit-any
  rowKey: (row: T) => string
  label: string
  selected?: string
  sort?: SortingState
  hidden?: VisibilityState
  keepOrder?: boolean
}>()
const emit = defineEmits<{
  select: [row: T, open: boolean]
  'update:sort': [sort: SortingState]
}>()

const sorting = ref<SortingState>(props.sort ?? [])
const sizes = ref({})
const table = useVueTable({
  get data() {
    return props.rows
  },
  get columns() {
    return props.columns
  },
  state: {
    get sorting() {
      return props.keepOrder ? [] : sorting.value
    },
    get columnVisibility() {
      return props.hidden ?? {}
    },
    get columnSizing() {
      return sizes.value
    },
  },
  getRowId: (row) => props.rowKey(row),
  columnResizeMode: 'onChange',
  onColumnSizingChange: (next) =>
    (sizes.value = typeof next === 'function' ? next(sizes.value) : next),
  onSortingChange: (next) => {
    sorting.value = typeof next === 'function' ? next(sorting.value) : next
    emit('update:sort', sorting.value)
  },
  sortDescFirst: false,
  getCoreRowModel: getCoreRowModel(),
  getSortedRowModel: getSortedRowModel(),
})

const viewport = ref<HTMLElement>()
const probe = ref<HTMLElement>()
const { height } = useElementSize(viewport)
const { height: rowHeight } = useElementSize(probe)
const { y } = useScroll(viewport)
const all = computed(() => table.getRowModel().rows)
const size = computed(() => rowHeight.value || 40)
const start = computed(() => Math.max(0, Math.floor(y.value / size.value) - 6))
const end = computed(() =>
  Math.min(
    all.value.length,
    Math.ceil((y.value + (height.value || 600)) / size.value) + 6,
  ),
)
const visible = computed(() => all.value.slice(start.value, end.value))
const template = computed(() =>
  table
    .getVisibleLeafColumns()
    .map((c) =>
      c.id in sizes.value
        ? `${c.getSize()}px`
        : c.columnDef.meta?.grow
          ? `minmax(${c.getSize()}px, 1fr)`
          : `${c.getSize()}px`,
    )
    .join(' '),
)

function move(event: KeyboardEvent) {
  const index = all.value.findIndex((row) => row.id === props.selected)
  const page = Math.max(1, Math.floor(height.value / size.value) - 1)
  const steps: Record<string, number> = {
    ArrowDown: 1,
    ArrowUp: -1,
    PageDown: page,
    PageUp: -page,
    Home: -Infinity,
    End: Infinity,
  }
  if (event.key === 'Enter' && index >= 0) {
    event.preventDefault()
    emit('select', all.value[index].original, true)
    return
  }
  if (!(event.key in steps) || !all.value.length) return
  event.preventDefault()
  const next = Math.min(
    all.value.length - 1,
    Math.max(0, index < 0 ? 0 : index + steps[event.key]),
  )
  emit('select', all.value[next].original, false)
  const view = viewport.value!
  const top = next * size.value
  if (top < view.scrollTop) view.scrollTop = top
  else if (top + size.value * 2 > view.scrollTop + view.clientHeight)
    view.scrollTop = top + size.value * 2 - view.clientHeight
}

watch(
  () => sorting.value,
  () => viewport.value && (viewport.value.scrollTop = 0),
)
</script>

<template>
  <div
    ref="viewport"
    role="grid"
    tabindex="0"
    :aria-label="label"
    :aria-rowcount="all.length + 1"
    :aria-activedescendant="
      selected && visible.some((r) => r.id === selected)
        ? `row-${selected}`
        : undefined
    "
    class="relative min-h-0 flex-1 overflow-auto rounded-xl bg-card ring-1 ring-foreground/10 outline-none focus-visible:ring-2 focus-visible:ring-ring"
    @keydown="move"
  >
    <div ref="probe" class="absolute h-(--row) w-0" aria-hidden="true" />
    <div role="rowgroup" class="sticky top-0 z-10 min-w-fit bg-card">
      <div
        role="row"
        aria-rowindex="1"
        class="grid border-b"
        :style="{ gridTemplateColumns: template }"
      >
        <div
          v-for="header in table.getFlatHeaders()"
          :key="header.id"
          role="columnheader"
          :aria-sort="
            header.column.getIsSorted() === 'asc'
              ? 'ascending'
              : header.column.getIsSorted() === 'desc'
                ? 'descending'
                : header.column.getCanSort()
                  ? 'none'
                  : undefined
          "
          class="group/head relative flex h-9 min-w-0 items-center text-xs font-medium text-muted-foreground"
        >
          <button
            v-if="header.column.getCanSort() && !keepOrder"
            type="button"
            class="flex h-full min-w-0 flex-1 items-center gap-1 px-3 outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
            :class="header.column.columnDef.meta?.right && 'justify-end'"
            @click="header.column.toggleSorting()"
          >
            <span class="truncate"
              ><FlexRender
                :render="header.column.columnDef.header"
                :props="header.getContext()"
            /></span>
            <ArrowUp
              v-if="header.column.getIsSorted() === 'asc'"
              class="size-3 shrink-0"
              aria-hidden="true"
            />
            <ArrowDown
              v-if="header.column.getIsSorted() === 'desc'"
              class="size-3 shrink-0"
              aria-hidden="true"
            />
          </button>
          <span
            v-else
            class="truncate px-3"
            :class="header.column.columnDef.meta?.right && 'ml-auto'"
          >
            <FlexRender
              :render="header.column.columnDef.header"
              :props="header.getContext()"
            />
          </span>
          <div
            class="absolute top-2 right-0 h-5 w-1 cursor-col-resize touch-none rounded bg-border opacity-0 group-hover/head:opacity-100"
            aria-hidden="true"
            @mousedown="header.getResizeHandler()($event)"
            @touchstart="header.getResizeHandler()($event)"
          />
        </div>
      </div>
    </div>
    <div
      v-if="all.length"
      role="rowgroup"
      class="relative min-w-fit"
      :style="{ height: `${all.length * size}px` }"
    >
      <div :style="{ transform: `translateY(${start * size}px)` }">
        <div
          v-for="(row, index) in visible"
          :id="`row-${row.id}`"
          :key="row.id"
          role="row"
          :aria-rowindex="start + index + 2"
          :aria-selected="row.id === selected"
          class="grid h-(--row) cursor-default items-center border-b border-border/50 hover:bg-muted/60 aria-selected:bg-accent aria-selected:text-accent-foreground"
          :style="{ gridTemplateColumns: template }"
          @click="emit('select', row.original, true)"
        >
          <div
            v-for="item in row.getVisibleCells()"
            :key="item.id"
            role="gridcell"
            class="min-w-0 truncate px-3"
            :class="item.column.columnDef.meta?.right && 'tabular text-right'"
          >
            <FlexRender
              :render="item.column.columnDef.cell"
              :props="item.getContext()"
            />
          </div>
        </div>
      </div>
    </div>
    <slot v-else name="empty" />
  </div>
</template>
