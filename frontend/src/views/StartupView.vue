<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { h } from 'vue'
import { RefreshCw, SearchX } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import PageHeader from '@/components/PageHeader.vue'
import SearchBox from '@/components/SearchBox.vue'
import Segmented from '@/components/Segmented.vue'
import StatusNote from '@/components/StatusNote.vue'
import { api, type Inventory, type InventoryItem } from '@/lib/api'
import { capital, dateTime, missing } from '@/lib/format'
import { poll } from '@/lib/store'

const data = shallowRef<Inventory>()
const view = ref<'startup' | 'services' | 'tasks'>('startup')
const query = ref('')
const busy = ref(false)
async function load() {
  busy.value = true
  try {
    data.value = await api.inventory()
  } finally {
    busy.value = false
  }
}
poll(load, () => 30_000)

const group = computed(() => data.value?.[view.value])
const rows = computed(() => {
  const text = query.value.trim().toLowerCase()
  return (group.value?.items ?? []).filter(
    (i) =>
      !text || `${i.name} ${i.detail} ${i.state}`.toLowerCase().includes(text),
  )
})
const good = new Set(['running', 'enabled', 'ready', 'scheduled'])
const columns = computed<ColumnDef<InventoryItem>[]>(() => [
  {
    id: 'name',
    header: 'Name',
    size: 240,
    accessorFn: (r) => r.name.toLowerCase(),
    meta: { grow: true },
    cell: ({ row }) => h('span', { class: 'font-medium' }, row.original.name),
  },
  {
    id: 'state',
    header: 'State',
    size: 120,
    accessorKey: 'state',
    cell: ({ row }) =>
      h(
        Badge,
        {
          variant:
            row.original.state === 'failed'
              ? 'destructive'
              : good.has(row.original.state)
                ? 'secondary'
                : 'outline',
        },
        () => capital(row.original.state),
      ),
  },
  {
    id: 'start',
    header: view.value === 'services' ? 'Starts' : 'Runs',
    size: 130,
    accessorKey: 'start',
    cell: ({ row }) =>
      row.original.start ? capital(row.original.start) : missing,
  },
  ...(view.value === 'tasks'
    ? [
        {
          id: 'next',
          header: 'Next run',
          size: 170,
          accessorKey: 'next',
          cell: ({ row }) => dateTime(row.original.next),
        } as ColumnDef<InventoryItem>,
      ]
    : []),
  {
    id: 'detail',
    header: 'Details',
    size: 260,
    accessorKey: 'detail',
    meta: { grow: true },
  },
])
const selected = ref<string>()
const id = (row: InventoryItem) => row.id.replace(/[^\w-]/g, '_')
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Startup and services"
      description="What runs by itself on this computer. This list is read-only."
    >
      <SearchBox
        v-model="query"
        label="Filter this list"
        placeholder="Filter this list"
      />
      <Segmented
        v-model="view"
        label="Show"
        :options="[
          { value: 'startup', label: 'Startup apps' },
          { value: 'services', label: 'Services' },
          { value: 'tasks', label: 'Scheduled tasks' },
        ]"
      />
      <Button
        variant="outline"
        size="icon-sm"
        aria-label="Refresh"
        @click="load().catch(() => {})"
        ><RefreshCw :class="busy && 'animate-spin'" aria-hidden="true"
      /></Button>
    </PageHeader>
    <div
      v-if="!data"
      class="flex flex-col gap-2"
      role="status"
      aria-busy="true"
      aria-label="Loading"
    >
      <Skeleton v-for="i in 8" :key="i" class="h-10" />
    </div>
    <template v-else>
      <StatusNote :status="group?.status" />
      <DataTable
        :key="view"
        :label="view"
        :rows="rows"
        :columns="columns"
        :row-key="id"
        :selected="selected"
        :sort="[{ id: 'name', desc: false }]"
        @select="(row) => (selected = id(row))"
      >
        <template #empty
          ><EmptyState
            :icon="SearchX"
            title="Nothing to show"
            text="No items match."
        /></template>
      </DataTable>
    </template>
  </div>
</template>
