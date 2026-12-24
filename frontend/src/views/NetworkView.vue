<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { h } from 'vue'
import { SearchX } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Button } from '@/components/ui/button'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import PageHeader from '@/components/PageHeader.vue'
import SearchBox from '@/components/SearchBox.vue'
import Segmented from '@/components/Segmented.vue'
import StatusNote from '@/components/StatusNote.vue'
import { api, type Socket, type Status } from '@/lib/api'
import {
  capital,
  dateTime,
  missing,
  number,
  rate,
  shortDate,
} from '@/lib/format'
import { openProcess, overview, poll, settings } from '@/lib/store'

type Row = Socket & { lastSeen?: number }
const live = shallowRef<Row[]>([])
const closed = shallowRef<Row[]>([])
const names = shallowRef<Record<string, string>>({})
const status = shallowRef<Status>()
const view = ref<'all' | 'listening' | 'connected' | 'closed'>('all')
const query = ref('')
const loaded = ref(false)

poll(
  async () => {
    const [list, ended] = await Promise.all([api.sockets(), api.closed()])
    live.value = list.rows
    closed.value = ended
    status.value = list.status
    loaded.value = list.status.state !== ''
    names.value = settings.value?.resolveHosts
      ? await api.resolve([
          ...new Set(list.rows.map((r) => r.remoteIP).filter(Boolean)),
        ])
      : {}
  },
  () => 2500,
)

const fresh = (row: Row) =>
  row.firstSeen > 0 && Date.now() - row.firstSeen < 60_000 && !row.lastSeen
const address = (ip: string, port: number) =>
  ip.includes(':') ? `[${ip}]:${port}` : `${ip}:${port}`
const remote = (row: Row) =>
  row.remoteIP
    ? address(names.value[row.remoteIP] || row.remoteIP, row.remotePort)
    : missing
const rows = computed(() => {
  const text = query.value.trim().toLowerCase()
  const base =
    view.value === 'closed'
      ? closed.value
      : view.value === 'listening'
        ? live.value.filter((r) => r.state === 'listening')
        : view.value === 'connected'
          ? live.value.filter((r) => r.remoteIP)
          : live.value
  return text
    ? base.filter((r) =>
        `${r.protocol} ${address(r.localIP, r.localPort)} ${r.remoteIP} ${remote(r)} ${r.state} ${r.pid} ${r.process} ${r.user}`
          .toLowerCase()
          .includes(text),
      )
    : base
})
const columns: ColumnDef<Row>[] = [
  {
    id: 'process',
    header: 'Process',
    size: 180,
    accessorFn: (r) => r.process.toLowerCase(),
    meta: { grow: true },
    cell: ({ row }) =>
      h('span', { class: 'flex min-w-0 items-center gap-2' }, [
        h(
          'span',
          {
            class: row.original.process
              ? 'truncate font-medium'
              : 'text-muted-foreground',
          },
          row.original.process || 'Unknown',
        ),
        fresh(row.original)
          ? h(Badge, { variant: 'secondary' }, () => 'New')
          : null,
      ]),
  },
  {
    id: 'protocol',
    header: 'Type',
    size: 80,
    accessorKey: 'protocol',
    cell: ({ row }) => row.original.protocol.toUpperCase(),
  },
  {
    id: 'local',
    header: 'Local address',
    size: 220,
    accessorKey: 'localPort',
    cell: ({ row }) => address(row.original.localIP, row.original.localPort),
  },
  {
    id: 'remote',
    header: 'Remote address',
    size: 240,
    accessorFn: remote,
    meta: { grow: true },
    cell: ({ row }) => remote(row.original),
  },
  {
    id: 'state',
    header: 'State',
    size: 120,
    accessorKey: 'state',
    cell: ({ row }) =>
      row.original.lastSeen
        ? `Ended ${shortDate(row.original.lastSeen)}`
        : capital(row.original.state),
  },
  {
    id: 'pid',
    header: 'PID',
    size: 80,
    accessorKey: 'pid',
    meta: { right: true },
    cell: ({ row }) => row.original.pid || missing,
  },
]
const key = (r: Row) =>
  `${r.protocol}-${r.localIP}-${r.localPort}-${r.remoteIP}-${r.remotePort}-${r.pid}-${r.lastSeen ?? 0}`.replace(
    /[^\w-]/g,
    '_',
  )
const selected = ref<Row>()
const open = ref(false)
const facts = computed(() => {
  const r = selected.value
  return r
    ? [
        ['Process', r.process || 'Unknown'],
        ['PID', String(r.pid || missing)],
        ['User', r.user || missing],
        ['Type', r.protocol.toUpperCase()],
        ['Local', address(r.localIP, r.localPort)],
        ['Remote', remote(r)],
        ['State', capital(r.state)],
        [
          'First seen',
          r.firstSeen ? dateTime(r.firstSeen) : 'Before Sysvira started',
        ],
      ]
    : []
})
const interfaces = computed(
  () => overview.value?.interfaces.filter((i) => !i.loopback) ?? [],
)
const wifi = (name: string) =>
  overview.value?.hardware.wifi.find((w) => w.interface === name) ??
  (overview.value?.hardware.wifi.length === 1 &&
  /wi-?fi|wlan|wireless/i.test(name)
    ? overview.value.hardware.wifi[0]
    : undefined)
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Network"
      :description="`${number(live.length)} sockets, ${number(live.filter((r) => r.state === 'listening').length)} listening`"
    >
      <SearchBox
        v-model="query"
        label="Filter sockets"
        placeholder="Address, port or process"
      />
      <Segmented
        v-model="view"
        label="Show"
        :options="[
          { value: 'all', label: 'All' },
          { value: 'listening', label: 'Listening' },
          { value: 'connected', label: 'Connected' },
          { value: 'closed', label: 'Recently closed' },
        ]"
      />
    </PageHeader>
    <ul
      class="flex shrink-0 gap-3 overflow-x-auto p-px"
      tabindex="0"
      aria-label="Network interfaces"
    >
      <li
        v-for="item in interfaces"
        :key="item.name"
        class="w-64 shrink-0 rounded-xl bg-card p-3 ring-1 ring-foreground/10"
      >
        <p class="flex items-center justify-between gap-2">
          <span class="truncate font-medium">{{ item.name }}</span><Badge
            :variant="item.up ? 'secondary' : 'outline'"
            >{{ item.up ? 'Up' : 'Down' }}</Badge
          >
        </p>
        <p class="tabular mt-1 text-xs text-muted-foreground">
          Down {{ rate(item.down) }} · Up {{ rate(item.upload) }}
        </p>
        <p
          class="truncate text-xs text-muted-foreground"
          :title="item.addresses.join(', ')"
        >
          {{ item.addresses[0] ?? 'No address'
          }}<template v-if="wifi(item.name)">
            · Wi-Fi signal {{ wifi(item.name)?.signal }}%</template
          >
        </p>
        <p
          v-if="item.errors || item.drops"
          class="tabular text-xs text-warning"
        >
          {{ number(item.errors) }} errors, {{ number(item.drops) }} dropped
        </p>
      </li>
    </ul>
    <StatusNote :status="status" />
    <DataTable
      label="Sockets"
      :rows="rows"
      :columns="columns"
      :row-key="key"
      :selected="selected && key(selected)"
      :sort="[{ id: 'process', desc: false }]"
      @select="
        (row, now) => {
          selected = row
          open = now
        }
      "
    >
      <template #empty
        ><EmptyState
          v-if="loaded"
          :icon="SearchX"
          title="No matching sockets"
          :text="
            view === 'closed'
              ? 'Connections that end while Sysvira runs appear here.'
              : 'Try another address, port or process.'
          "
      /></template>
    </DataTable>
    <Sheet v-model:open="open">
      <SheetContent>
        <SheetHeader
          ><SheetTitle class="text-base">Socket details</SheetTitle
          ><SheetDescription
            >A listed connection isn’t a sign of a problem by
            itself.</SheetDescription
          ></SheetHeader
        >
        <dl class="px-4">
          <div
            v-for="[name, value] in facts"
            :key="name"
            class="flex justify-between gap-4 border-b py-2"
          >
            <dt class="text-muted-foreground">{{ name }}</dt>
            <dd class="tabular min-w-0 text-right font-medium break-all">
              {{ value }}
            </dd>
          </div>
        </dl>
        <Button
          v-if="selected?.pid"
          variant="outline"
          class="mx-4"
          @click="openProcess(selected.pid)"
          >Open process</Button
        >
      </SheetContent>
    </Sheet>
  </div>
</template>
