<script setup lang="ts">
import { computed, h, ref } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { useLocalStorage } from '@vueuse/core'
import { Plus, Server } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import Meter from '@/components/Meter.vue'
import PageHeader from '@/components/PageHeader.vue'
import SearchBox from '@/components/SearchBox.vue'
import Segmented from '@/components/Segmented.vue'
import { missing, percent, rate } from '@/lib/format'
import type { Machine } from '../api'
import { add, facts } from '../format'
import KeyDialog from '../KeyDialog.vue'
import OnlineMark from '../OnlineMark.vue'
import { can, go, link, machines, openAlerts, state } from '../store'

const view = useLocalStorage<'cards' | 'table'>('hub.view', 'cards')
const only = ref<'all' | 'attention' | 'offline'>('all')
const query = ref('')
const adding = ref(false)
const attention = computed(() => machines.value.filter((m) => m.alerts))
const away = computed(() => machines.value.filter((m) => !m.online))
const filters = computed(() => [
  { value: 'all' as const, label: `All ${machines.value.length}` },
  {
    value: 'attention' as const,
    label: `Needs attention ${attention.value.length}`,
  },
  { value: 'offline' as const, label: `Offline ${away.value.length}` },
])
const shown = computed(() => {
  const list =
    only.value === 'attention'
      ? attention.value
      : only.value === 'offline'
        ? away.value
        : machines.value
  const text = query.value.trim().toLowerCase()
  return list.filter((m) =>
    `${m.name} ${m.os} ${m.address}`.toLowerCase().includes(text),
  )
})
const summary = computed(
  () =>
    `${machines.value.length} machines · ${machines.value.length - away.value.length} online · ${openAlerts.value} open alerts`,
)
const tone = (m: Machine) =>
  !m.alerts
    ? 'text-muted-foreground'
    : m.note.endsWith('acknowledged')
      ? 'text-primary'
      : m.severity === 'critical'
        ? 'text-destructive'
        : 'text-warning'
const bars = (m: Machine) =>
  [
    ['CPU', m.cpu, '--chart-1'],
    ['Memory', m.memory, '--chart-2'],
    ['Disk', m.disk, '--chart-4'],
  ] as [string, number | null, string][]

const number = (
  id: string,
  header: string,
  get: (m: Machine) => number | null,
  text: (v: number | null) => string,
  size = 90,
): ColumnDef<Machine> => ({
  id,
  header,
  size,
  accessorFn: get,
  sortDescFirst: true,
  meta: { right: true },
  cell: ({ row }) => text(get(row.original)),
})
const columns: ColumnDef<Machine>[] = [
  {
    accessorKey: 'name',
    header: 'Machine',
    size: 150,
    meta: { grow: true },
    cell: ({ row }) =>
      h('span', { class: 'font-medium', title: row.original.os }, [
        row.original.name,
      ]),
  },
  {
    id: 'status',
    header: 'Status',
    size: 100,
    accessorFn: (m) => (m.online ? 'Online' : 'Offline'),
    cell: ({ row }) => h(OnlineMark, { online: row.original.online }),
  },
  number('cpu', 'CPU', (m) => m.cpu, percent, 76),
  number('memory', 'Memory', (m) => m.memory, percent, 86),
  number('disk', 'Disk', (m) => m.disk, percent, 76),
  number('network', 'Network', (m) => add(m.down, m.up), rate, 112),
  {
    accessorKey: 'busiest',
    header: 'Busiest app',
    size: 130,
    cell: ({ row }) => row.original.busiest || missing,
  },
  {
    accessorKey: 'note',
    header: 'Needs attention',
    size: 210,
    meta: { grow: true },
    cell: ({ row }) =>
      h(
        'span',
        { class: tone(row.original), title: row.original.note },
        row.original.note || 'No open alerts',
      ),
  },
]
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader title="Machines" :description="summary">
      <Segmented
        v-model="view"
        label="View"
        :options="[
          { value: 'cards', label: 'Cards' },
          { value: 'table', label: 'Table' },
        ]"
      />
      <Button
        v-if="can('everything')"
        size="sm"
        class="max-sm:h-11"
        @click="adding = true"
        ><Plus aria-hidden="true" />Add an agent</Button
      >
    </PageHeader>
    <div v-if="machines.length" class="flex flex-wrap items-center gap-3">
      <SearchBox
        v-model="query"
        label="Filter machines"
        placeholder="Search machines"
      />
      <Segmented
        v-model="only"
        label="Show"
        :options="filters"
        class="max-w-full flex-wrap"
      />
    </div>
    <EmptyState
      v-if="state && !machines.length"
      :icon="Server"
      title="No machines yet"
      text="Create a key here, then run Sysvira setup on another computer and choose Agent."
    >
      <Button v-if="can('everything')" @click="adding = true"
        >Create a key</Button
      >
    </EmptyState>
    <EmptyState
      v-else-if="state && !shown.length"
      :icon="Server"
      title="No machines match"
      text="Change the search or the filter."
    />
    <DataTable
      v-else-if="view === 'table'"
      :rows="shown"
      :columns="columns"
      :row-key="(m) => m.id"
      label="Machines"
      class="min-h-60"
      @select="(m, open) => open && go('machine', m.id)"
    />
    <ul
      v-else
      class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17.5rem),1fr))] gap-4"
    >
      <li v-for="m in shown" :key="m.id">
        <a
          :href="link('machine', m.id)"
          class="flex h-full flex-col gap-3 rounded-xl bg-card p-4 ring-1 ring-foreground/10 outline-none hover:ring-primary focus-visible:ring-2 focus-visible:ring-ring"
        >
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <p class="truncate font-semibold">{{ m.name }}</p>
              <p class="truncate text-xs text-muted-foreground">
                {{ facts(m) }}
              </p>
            </div>
            <OnlineMark :online="m.online" />
          </div>
          <dl class="flex flex-col gap-2 text-[0.8125rem]">
            <div
              v-for="[name, value, color] in bars(m)"
              :key="name"
              class="grid grid-cols-[4rem_1fr_2.5rem] items-center gap-2"
            >
              <dt class="text-muted-foreground">{{ name }}</dt>
              <dd class="contents">
                <Meter
                  :value="value"
                  :label="`${m.name} ${name}`"
                  :tone="`var(${color})`"
                /><span class="tabular text-right font-medium">{{
                  percent(value)
                }}</span>
              </dd>
            </div>
          </dl>
          <p
            class="mt-auto truncate text-[0.8125rem]"
            :class="tone(m)"
            :title="m.note"
          >
            {{ m.note || 'No open alerts'
            }}<template v-if="m.alerts > 1">
              and {{ m.alerts - 1 }} more</template
            >
          </p>
        </a>
      </li>
    </ul>
    <KeyDialog v-model="adding" />
  </div>
</template>
