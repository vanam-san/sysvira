<script setup lang="ts">
import { computed, ref } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { SearchX } from '@lucide/vue'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import Segmented from '@/components/Segmented.vue'
import { capital, missing, rate } from '@/lib/format'
import type { MachineDetail, SocketList } from './api'
import { useLive } from './live'
import LiveBar from './LiveBar.vue'

type Row = SocketList['rows'][number]
const props = defineProps<{ data: MachineDetail }>()
const { data, paused, status, at } = useLive<SocketList>(
  props.data.machine.id,
  'connections',
  4000,
)
const query = ref('')
const view = ref<'open' | 'listening'>('open')
const place = (ip: string, port: number) =>
  ip ? `${ip.includes(':') ? `[${ip}]` : ip}:${port}` : missing
const key = (r: Row) =>
  `${r.protocol}|${r.localIP}|${r.localPort}|${r.remoteIP}|${r.remotePort}|${r.pid}`
const count = (listening: boolean) =>
  data.value?.rows.filter((r) => (r.state === 'listening') === listening)
    .length ?? 0
const rows = computed(() => {
  const text = query.value.trim().toLowerCase()
  return (data.value?.rows ?? []).filter(
    (r) =>
      (r.state === 'listening') === (view.value === 'listening') &&
      `${r.process} ${r.pid} ${place(r.localIP, r.localPort)} ${place(r.remoteIP, r.remotePort)}`
        .toLowerCase()
        .includes(text),
  )
})
const flow = (id: 'down' | 'up', header: string): ColumnDef<Row> => ({
  id,
  header,
  size: 104,
  accessorFn: (r) => r[id],
  sortDescFirst: true,
  sortingFn: (a, b) => (a.original[id] ?? -1) - (b.original[id] ?? -1),
  meta: { right: true },
  cell: ({ row }) => rate(row.original[id]),
})
const columns = computed<ColumnDef<Row>[]>(() => [
  {
    accessorKey: 'process',
    header: 'App',
    size: 160,
    meta: { grow: true },
    cell: ({ row }) => row.original.process || 'Not shared',
  },
  {
    id: 'local',
    header: 'This machine',
    size: 200,
    accessorFn: (r) => place(r.localIP, r.localPort),
  },
  ...(view.value === 'open'
    ? [
        {
          id: 'remote',
          header: 'Other side',
          size: 210,
          accessorFn: (r: Row) => place(r.remoteIP, r.remotePort),
        },
        flow('down', 'Download'),
        flow('up', 'Upload'),
      ]
    : []),
  {
    accessorKey: 'state',
    header: 'State',
    size: 120,
    cell: ({ row }) => capital(row.original.state),
  },
  {
    accessorKey: 'protocol',
    header: 'Protocol',
    size: 90,
    cell: ({ row }) => row.original.protocol.toUpperCase(),
  },
])
</script>

<template>
  <div class="flex min-h-80 flex-1 flex-col gap-3">
    <LiveBar
      v-model:query="query"
      v-model:paused="paused"
      what="connections"
      :at="at"
      :status="status"
      :note="data?.status"
    >
      <Segmented
        v-model="view"
        label="Show"
        :options="[
          { value: 'open', label: `Connections ${count(false)}` },
          { value: 'listening', label: `Listening ports ${count(true)}` },
        ]"
      />
    </LiveBar>
    <DataTable
      v-if="data"
      :key="view"
      :rows="rows"
      :columns="columns"
      :row-key="key"
      label="Connections"
    >
      <template #empty
        ><EmptyState
          :icon="SearchX"
          title="No connections match"
          text="Change the search or the filter."
      /></template>
    </DataTable>
  </div>
</template>
