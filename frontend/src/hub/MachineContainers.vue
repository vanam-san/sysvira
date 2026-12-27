<script setup lang="ts">
import { computed, h, ref } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { Box } from '@lucide/vue'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import StackChart from '@/components/StackChart.vue'
import { bytes, capital, percent, rate } from '@/lib/format'
import type { Container, MachineDetail, Status } from './api'
import { colours } from './format'
import { useLive } from './live'
import LiveBar from './LiveBar.vue'

const props = defineProps<{ data: MachineDetail }>()
const { data, paused, status, at } = useLive<{
  rows: Container[]
  status: Status
}>(props.data.machine.id, 'containers', 5000)
const query = ref('')
const rows = computed(() =>
  (data.value?.rows ?? []).filter((r) =>
    `${r.name} ${r.image}`
      .toLowerCase()
      .includes(query.value.trim().toLowerCase()),
  ),
)
const pick = colours()
const history = computed(() => props.data.history)
const colors = computed(() => pick(history.value.containers.map((c) => c.name)))
const graphs = computed(() =>
  (
    [
      ['CPU', 'cpu', percent],
      ['Memory', 'memory', bytes],
    ] as const
  ).map(([title, field, format]) => ({
    title,
    format,
    bands: history.value.containers.map((c) => ({
      name: c.name,
      color: colors.value[c.name],
      values: c[field],
    })),
  })),
)
const number = (
  id: 'cpu' | 'memory' | 'network' | 'disk',
  header: string,
  text: (v: number | null) => string,
): ColumnDef<Container> => ({
  id,
  header,
  size: 108,
  accessorFn: (r) => r[id],
  sortDescFirst: true,
  sortingFn: (a, b) => (a.original[id] ?? -1) - (b.original[id] ?? -1),
  meta: { right: true },
  cell: ({ row }) => text(row.original[id]),
})
const columns: ColumnDef<Container>[] = [
  {
    accessorKey: 'name',
    header: 'Container',
    size: 170,
    meta: { grow: true },
    cell: ({ row }) => h('span', { class: 'font-medium' }, row.original.name),
  },
  { accessorKey: 'image', header: 'Image', size: 180, meta: { grow: true } },
  {
    accessorKey: 'state',
    header: 'State',
    size: 150,
    cell: ({ row }) => {
      const { state, health } = row.original
      return h(
        'span',
        {
          class:
            health === 'unhealthy'
              ? 'text-destructive'
              : state === 'running'
                ? 'text-success'
                : 'text-muted-foreground',
        },
        capital(state) + (health ? `, ${health}` : ''),
      )
    },
  },
  number('cpu', 'CPU', (v) => percent(v, 1)),
  number('memory', 'Memory', bytes),
  number('network', 'Network', rate),
  number('disk', 'Disk', rate),
]
</script>

<template>
  <div class="flex min-h-80 flex-1 flex-col gap-3">
    <LiveBar
      v-model:query="query"
      v-model:paused="paused"
      what="containers"
      :at="at"
      :status="status"
      :note="data?.status"
    />
    <div v-if="history.containers.length" class="grid gap-4 lg:grid-cols-2">
      <Card v-for="graph in graphs" :key="graph.title" class="min-w-0 gap-2">
        <CardHeader>
          <CardTitle class="flex flex-wrap items-center gap-x-3 gap-y-1"
            ><h2 class="mr-auto">{{ graph.title }}</h2>
            <span
              v-for="band in graph.bands"
              :key="band.name"
              class="flex items-center gap-1.5 text-xs font-normal"
              ><span
                class="size-2.5 rounded-[3px]"
                :style="{ background: `var(${band.color})` }"
                aria-hidden="true"
              />{{ band.name }}</span
            ></CardTitle
          >
        </CardHeader>
        <CardContent
          ><StackChart
            :times="history.times"
            :bands="graph.bands"
            :format="graph.format"
            :height="130"
            group="containers"
            :label="`Containers: ${graph.title}`"
        /></CardContent>
      </Card>
    </div>
    <DataTable
      v-if="data"
      :rows="rows"
      :columns="columns"
      :row-key="(r) => r.id"
      :sort="[{ id: 'cpu', desc: true }]"
      label="Containers"
      class="min-h-56"
    >
      <template #empty
        ><EmptyState
          :icon="Box"
          title="No containers"
          text="No containers run on this machine, or none match the search."
      /></template>
    </DataTable>
  </div>
</template>
