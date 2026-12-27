<script setup lang="ts">
import { computed, h, ref } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { SearchX } from '@lucide/vue'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import Segmented from '@/components/Segmented.vue'
import { capital } from '@/lib/format'
import type { Inventory, MachineDetail } from './api'
import { useLive } from './live'
import LiveBar from './LiveBar.vue'

type Item = Inventory['services']['items'][number]
const props = defineProps<{ data: MachineDetail }>()
const { data, paused, status, at } = useLive<Inventory>(
  props.data.machine.id,
  'services',
  30_000,
)
const query = ref('')
const view = ref<'services' | 'startup' | 'tasks'>('services')
const count = (name: typeof view.value) => data.value?.[name].items.length ?? 0
const rows = computed(() => {
  const text = query.value.trim().toLowerCase()
  return (data.value?.[view.value].items ?? [])
    .filter((r) => `${r.name} ${r.detail}`.toLowerCase().includes(text))
    .sort((a, b) => Number(b.state === 'failed') - Number(a.state === 'failed'))
})
const columns: ColumnDef<Item>[] = [
  {
    accessorKey: 'name',
    header: 'Name',
    size: 220,
    meta: { grow: true },
    cell: ({ row }) => h('span', { class: 'font-medium' }, row.original.name),
  },
  {
    accessorKey: 'state',
    header: 'State',
    size: 120,
    cell: ({ row }) =>
      h(
        'span',
        {
          class:
            row.original.state === 'failed'
              ? 'font-medium text-destructive'
              : ['running', 'enabled', 'scheduled'].includes(row.original.state)
                ? 'text-success'
                : 'text-muted-foreground',
        },
        capital(row.original.state),
      ),
  },
  { accessorKey: 'start', header: 'Starts', size: 130 },
  { accessorKey: 'detail', header: 'About', size: 240, meta: { grow: true } },
]
</script>

<template>
  <div class="flex min-h-80 flex-1 flex-col gap-3">
    <LiveBar
      v-model:query="query"
      v-model:paused="paused"
      what="services"
      :at="at"
      :status="status"
      :note="data?.[view].status"
    >
      <Segmented
        v-model="view"
        label="Show"
        :options="[
          { value: 'services', label: `Services ${count('services')}` },
          { value: 'startup', label: `Startup ${count('startup')}` },
          { value: 'tasks', label: `Scheduled ${count('tasks')}` },
        ]"
        class="max-w-full flex-wrap"
      />
    </LiveBar>
    <DataTable
      v-if="data"
      :key="view"
      :rows="rows"
      :columns="columns"
      :row-key="(r) => r.id"
      label="Services and startup"
    >
      <template #empty
        ><EmptyState
          :icon="SearchX"
          title="Nothing here"
          text="This machine reports none, or none match the search."
      /></template>
    </DataTable>
  </div>
</template>
