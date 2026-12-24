<script setup lang="ts">
import { computed, h, ref, shallowRef, watch } from 'vue'
import type {
  ColumnDef,
  SortingState,
  VisibilityState,
} from '@tanstack/vue-table'
import { useLocalStorage } from '@vueuse/core'
import {
  ChevronDown,
  ChevronRight,
  Columns3,
  FileSearch,
  ListTree,
  Pause,
  Pin,
  PinOff,
  Play,
  SearchX,
} from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import PageHeader from '@/components/PageHeader.vue'
import SearchBox from '@/components/SearchBox.vue'
import StatusNote from '@/components/StatusNote.vue'
import ProcessSheet from './ProcessSheet.vue'
import { api, type ProcessRow, type Status } from '@/lib/api'
import { bytes, capital, dateTime, missing, percent, rate } from '@/lib/format'
import { arrange, type TreeRow } from '@/lib/tree'
import { fail, focusPID, poll } from '@/lib/store'

const rows = shallowRef<ProcessRow[]>([])
const status = shallowRef<Status>()
const loaded = ref(false)
const paused = ref(false)
const query = ref('')
const tree = useLocalStorage('processes.tree', false)
const pinned = useLocalStorage<string[]>('processes.pinned', [])
const hidden = useLocalStorage<VisibilityState>('processes.hidden', {
  cpuTime: false,
  started: false,
  state: false,
})
const sort = useLocalStorage<SortingState>('processes.sort', [
  { id: 'cpu', desc: true },
])
const collapsed = ref(new Set<number>())
const selected = ref<string>()
const open = ref(false)

poll(
  async () => {
    if (paused.value && loaded.value) return
    const list = await api.processes()
    rows.value = list.rows
    status.value = list.status
    loaded.value = list.rows.length > 0 || list.status.state !== ''
    if (focusPID.value) {
      const row = list.rows.find((r) => r.pid === focusPID.value)
      if (row) {
        selected.value = key(row)
        open.value = true
      }
      focusPID.value = undefined
    }
  },
  () => 1500,
)

const key = (row: { pid: number; started: number }) =>
  `${row.pid}-${row.started}`
const matches = computed(() => {
  const text = query.value.trim().toLowerCase()
  return text
    ? rows.value.filter(
        (r) =>
          r.name.toLowerCase().includes(text) ||
          String(r.pid).includes(text) ||
          r.user.toLowerCase().includes(text),
      )
    : rows.value
})
const shown = computed(() =>
  arrange(matches.value, {
    tree: tree.value && !query.value.trim(),
    collapsed: collapsed.value,
    pinned: pinned.value,
    sort: sort.value[0],
  }),
)
const current = computed(() =>
  rows.value.find((r) => key(r) === selected.value),
)
// A process that exits stays open in the panel with its last readings.
const last = shallowRef<ProcessRow>()
watch(current, (now) => now && (last.value = now))

function toggle(pid: number) {
  const next = new Set(collapsed.value)
  if (!next.delete(pid)) next.add(pid)
  collapsed.value = next
}
function pin(name: string) {
  pinned.value = pinned.value.includes(name)
    ? pinned.value.filter((n) => n !== name)
    : [...pinned.value, name]
}

const compare =
  (get: (r: TreeRow) => number | null) =>
  (a: { original: TreeRow }, b: { original: TreeRow }) =>
    (get(a.original) ?? -1) - (get(b.original) ?? -1)
const numeric = (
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
  sortingFn: compare(get),
  sortDescFirst: true,
  meta: { right: true },
  cell: ({ row }) => text(get(row.original)),
})
const columns: ColumnDef<TreeRow>[] = [
  {
    id: 'name',
    header: 'Name',
    size: 240,
    accessorKey: 'name',
    meta: { grow: true },
    cell: ({ row }) => {
      const item = row.original
      return h(
        'span',
        {
          class: 'flex min-w-0 items-center gap-1.5',
          style: { paddingLeft: `${Math.min(item.depth, 12) * 16}px` },
        },
        [
          item.children
            ? h(
                'button',
                {
                  type: 'button',
                  tabindex: -1,
                  class:
                    'grid size-5 shrink-0 place-items-center rounded hover:bg-foreground/10',
                  'aria-label': collapsed.value.has(item.pid)
                    ? `Expand ${item.name}`
                    : `Collapse ${item.name}`,
                  onClick: (e: Event) => {
                    e.stopPropagation()
                    toggle(item.pid)
                  },
                },
                h(collapsed.value.has(item.pid) ? ChevronRight : ChevronDown, {
                  class: 'size-3.5',
                }),
              )
            : tree.value && !query.value
              ? h('span', { class: 'w-5 shrink-0' })
              : null,
          h('span', { class: 'truncate font-medium' }, item.name),
          pinned.value.includes(item.name)
            ? h(Pin, {
                class: 'size-3 shrink-0 text-primary',
                'aria-label': 'Pinned',
              })
            : null,
        ],
      )
    },
  },
  { ...numeric('pid', 'PID', 84, (r) => r.pid, String), sortDescFirst: false },
  {
    id: 'user',
    header: 'User',
    size: 120,
    accessorKey: 'user',
    cell: ({ row }) => row.original.user || missing,
  },
  {
    id: 'state',
    header: 'State',
    size: 100,
    accessorKey: 'state',
    cell: ({ row }) => capital(row.original.state),
  },
  numeric(
    'cpu',
    'CPU',
    84,
    (r) => r.cpu,
    (v) => percent(v, 1),
  ),
  numeric('memory', 'Memory', 104, (r) => r.memory, bytes),
  numeric('threads', 'Threads', 88, (r) => r.threads, String),
  numeric('read', 'Disk read', 108, (r) => r.read, rate),
  numeric('write', 'Disk write', 108, (r) => r.write, rate),
  numeric(
    'cpuTime',
    'CPU time',
    100,
    (r) => r.cpuTime,
    (v) => (v == null ? missing : `${Math.round(v)} s`),
  ),
  numeric(
    'started',
    'Started',
    160,
    (r) => r.started,
    (v) => (v ? dateTime(v) : missing),
  ),
]
const names: Record<string, string> = Object.fromEntries(
  columns.map((c) => [c.id!, c.header as string]),
)
const choosing = ref(false)

const usage = ref<{
  path: string
  users: { pid: number; name: string }[]
  status: Status
}>()
async function whoUses() {
  try {
    const path = await api.chooseFile()
    if (path) usage.value = { path, ...(await api.whoUses(path)) }
  } catch (error) {
    fail(error)
  }
}
function show(pid: number) {
  usage.value = undefined
  const row = rows.value.find((r) => r.pid === pid)
  if (row) {
    selected.value = key(row)
    open.value = true
  }
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Processes"
      :description="
        loaded
          ? `${matches.length} of ${rows.length} processes${paused ? ', paused' : ''}`
          : 'Reading processes'
      "
    >
      <SearchBox
        v-model="query"
        label="Filter processes"
        placeholder="Name, PID or user"
      />
      <Button
        variant="outline"
        size="sm"
        :aria-pressed="tree"
        :class="tree && 'bg-accent text-accent-foreground'"
        @click="tree = !tree"
        ><ListTree aria-hidden="true" />Tree</Button
      >
      <Button variant="outline" size="sm" @click="paused = !paused"
        ><component :is="paused ? Play : Pause" aria-hidden="true" />{{
          paused ? 'Resume' : 'Pause'
        }}</Button
      >
      <Button variant="outline" size="sm" @click="choosing = true"
        ><Columns3 aria-hidden="true" />Columns</Button
      >
      <Button variant="outline" size="sm" @click="whoUses"
        ><FileSearch aria-hidden="true" />Who uses a file?</Button
      >
    </PageHeader>
    <StatusNote :status="status" />
    <DataTable
      v-model:sort="sort"
      label="Processes"
      :rows="shown"
      :columns="columns"
      :row-key="key"
      :selected="selected"
      :hidden="hidden"
      :keep-order="tree && !query.trim()"
      @select="
        (row, now) => {
          selected = key(row)
          open = now
        }
      "
    >
      <template #empty>
        <EmptyState
          v-if="loaded"
          :icon="SearchX"
          title="No matching processes"
          text="Try another name, PID or user."
        />
      </template>
    </DataTable>

    <ProcessSheet
      v-model:open="open"
      :row="current ?? last"
      :running="!!current"
      :pinned="pinned.includes((current ?? last)?.name ?? '')"
      @pin="pin"
    >
      <template #pin-icon
        ><component
          :is="pinned.includes((current ?? last)?.name ?? '') ? PinOff : Pin"
          aria-hidden="true"
      /></template>
    </ProcessSheet>

    <Dialog v-model:open="choosing">
      <DialogContent class="max-w-sm">
        <DialogHeader>
          <DialogTitle>Columns</DialogTitle>
          <DialogDescription
            >Drag a column's edge in the table to resize it.</DialogDescription
          >
        </DialogHeader>
        <div class="grid grid-cols-2 gap-3">
          <Label
            v-for="column in columns.slice(1)"
            :key="column.id"
            class="font-normal"
          >
            <Checkbox
              :model-value="hidden[column.id!] !== false"
              @update:model-value="
                (on) => (hidden = { ...hidden, [column.id!]: !!on })
              "
            />
            {{ names[column.id!] }}
          </Label>
        </div>
      </DialogContent>
    </Dialog>

    <Dialog :open="!!usage" @update:open="usage = undefined">
      <DialogContent v-if="usage" class="max-w-md">
        <DialogHeader>
          <DialogTitle>Who uses this file</DialogTitle>
          <DialogDescription class="break-all">{{
            usage.path
          }}</DialogDescription>
        </DialogHeader>
        <ul v-if="usage.users.length" class="flex flex-col">
          <li v-for="user in usage.users" :key="user.pid">
            <Button
              variant="ghost"
              class="w-full justify-between"
              @click="show(user.pid)"
              ><span class="truncate">{{ user.name }}</span
              ><span class="tabular text-muted-foreground"
                >PID {{ user.pid }}</span
              ></Button
            >
          </li>
        </ul>
        <p v-else>No process that Sysvira can check has this file open.</p>
        <StatusNote :status="usage.status" />
      </DialogContent>
    </Dialog>
  </div>
</template>
