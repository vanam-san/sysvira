<script setup lang="ts">
import { computed, h, ref } from 'vue'
import type { ColumnDef, SortingState } from '@tanstack/vue-table'
import { SearchX } from '@lucide/vue'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import Segmented from '@/components/Segmented.vue'
import { bytes, percent, rate } from '@/lib/format'
import { arrange, type TreeRow } from '@/lib/tree'
import type { MachineDetail, ProcessList } from './api'
import { add } from './format'
import { useLive } from './live'
import LiveBar from './LiveBar.vue'

const props = defineProps<{ data: MachineDetail }>()
const { data, paused, status, at } = useLive<ProcessList>(
  props.data.machine.id,
  'processes',
  3000,
)
const query = ref('')
const view = ref<'list' | 'tree' | 'apps'>('list')
const sort = ref<SortingState>([{ id: 'cpu', desc: true }])
const selected = ref<string>()
const rows = computed<TreeRow[]>(() => {
  const text = query.value.trim().toLowerCase()
  const list = (data.value?.rows ?? []).filter((r) =>
    `${r.name} ${r.user} ${r.pid}`.toLowerCase().includes(text),
  )
  if (view.value === 'apps') {
    const groups = new Map<string, TreeRow>()
    for (const row of list) {
      const group = groups.get(row.name)
      if (!group)
        groups.set(row.name, { ...row, depth: 0, children: 1, parent: 0 })
      else {
        group.children++
        group.threads += row.threads
        group.cpu = add(group.cpu, row.cpu)
        group.memory = add(group.memory, row.memory)
        group.read = add(group.read, row.read)
        group.write = add(group.write, row.write)
        if (group.user !== row.user) group.user = 'several'
      }
    }
    return [...groups.values()]
  }
  return arrange(list, {
    tree: view.value === 'tree' && !text,
    collapsed: new Set(),
    pinned: [],
    sort: sort.value[0],
  })
})
const number = (
  id: string,
  header: string,
  size: number,
  get: (r: TreeRow) => number | null,
  text: (v: number | null) => string,
): ColumnDef<TreeRow> => ({
  id,
  header,
  size,
  accessorFn: get,
  sortDescFirst: true,
  sortingFn: (a, b) => (get(a.original) ?? -1) - (get(b.original) ?? -1),
  meta: { right: true },
  cell: ({ row }) => text(get(row.original)),
})
const columns = computed<ColumnDef<TreeRow>[]>(() => [
  {
    accessorKey: 'name',
    header: 'Process',
    size: 180,
    meta: { grow: true },
    cell: ({ row }) =>
      h(
        'span',
        {
          class: 'font-medium',
          style: { paddingLeft: `${Math.min(row.original.depth, 8) * 16}px` },
        },
        row.original.name,
      ),
  },
  view.value === 'apps'
    ? number('children', 'Processes', 100, (r) => r.children, String)
    : number('pid', 'PID', 90, (r) => r.pid, String),
  { accessorKey: 'user', header: 'User', size: 130 },
  number(
    'cpu',
    'CPU',
    84,
    (r) => r.cpu,
    (v) => percent(v, 1),
  ),
  number('memory', 'Memory', 104, (r) => r.memory, bytes),
  number('disk', 'Disk', 112, (r) => add(r.read, r.write), rate),
  number('threads', 'Threads', 90, (r) => r.threads, String),
])
</script>

<template>
  <div class="flex min-h-80 flex-1 flex-col gap-3">
    <LiveBar
      v-model:query="query"
      v-model:paused="paused"
      what="processes"
      :at="at"
      :status="status"
      :note="data?.status"
    >
      <Segmented
        v-model="view"
        label="Arrange"
        :options="[
          { value: 'list', label: 'List' },
          { value: 'tree', label: 'Tree' },
          { value: 'apps', label: 'By app' },
        ]"
      />
    </LiveBar>
    <DataTable
      v-if="data"
      :rows="rows"
      :columns="columns"
      :row-key="(r) => `${r.pid}-${r.started}`"
      :sort="sort"
      :keep-order="view === 'tree' && !query.trim()"
      :selected="selected"
      label="Processes"
      @update:sort="(s) => (sort = s)"
      @select="(r) => (selected = `${r.pid}-${r.started}`)"
    >
      <template #empty
        ><EmptyState
          :icon="SearchX"
          title="No processes match"
          text="Change the search."
      /></template>
    </DataTable>
    <p v-if="data" class="text-xs text-muted-foreground">
      {{ rows.length }} shown. Command lines are never sent to the hub.
    </p>
  </div>
</template>
