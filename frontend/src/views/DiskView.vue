<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import type { ColumnDef } from '@tanstack/vue-table'
import { useElementSize, watchDebounced } from '@vueuse/core'
import {
  ChevronRight,
  Copy,
  Download,
  File,
  Folder,
  FolderOpen,
  FolderSearch,
  HardDrive,
  Home,
  SearchX,
  Square,
} from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Progress } from '@/components/ui/progress'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import DataTable from '@/components/DataTable.vue'
import EmptyState from '@/components/EmptyState.vue'
import Meter from '@/components/Meter.vue'
import PageHeader from '@/components/PageHeader.vue'
import SearchBox from '@/components/SearchBox.vue'
import StatusNote from '@/components/StatusNote.vue'
import {
  api,
  type Change,
  type Duplicates,
  type Entry,
  type Findings,
  type Listing,
  type SavedScan,
  type ScanView,
} from '@/lib/api'
import { bytes, dateTime, duration, number, percent } from '@/lib/format'
import { fail, info, overview, poll } from '@/lib/store'
import { treemap } from '@/lib/treemap'

const scan = shallowRef<ScanView>()
const listing = shallowRef<Listing>()
const findings = shallowRef<Findings>()
const duplicates = shallowRef<Duplicates>()
const saved = shallowRef<SavedScan[]>([])
const cross = ref(false)
const tab = ref('browse')
const running = computed(() => scan.value?.state === 'running')
const finished = computed(
  () => scan.value?.state === 'done' || scan.value?.state === 'cancelled',
)
let loadedFor = ''

async function refresh() {
  const now = await api.scan()
  if (now.state === 'done' || now.state === 'cancelled') {
    const id = now.root + now.progress.millis
    if (id !== loadedFor) {
      loadedFor = id
      const [list, found, history] = await Promise.all([
        api.list(''),
        api.findings(),
        api.savedScans(),
      ])
      listing.value = list
      findings.value = found
      saved.value = history
      after.value = ''
      before.value = ''
      changes.value = undefined
    }
  }
  scan.value = now
  if (duplicates.value?.state === 'running' || !duplicates.value)
    duplicates.value = await api.duplicates()
}
poll(refresh, () =>
  running.value || duplicates.value?.state === 'running' ? 250 : 1500,
)

async function start(path: string) {
  try {
    await api.startScan(path, cross.value)
    listing.value = undefined
    findings.value = undefined
    duplicates.value = undefined
    query.value = ''
    tab.value = 'browse'
    loadedFor = ''
    await refresh()
  } catch (error) {
    fail(error)
  }
}
async function choose() {
  try {
    const path = await api.chooseFolder()
    if (path) await start(path)
  } catch (error) {
    fail(error)
  }
}
async function open(path: string) {
  try {
    listing.value = await api.list(path)
    query.value = ''
  } catch (error) {
    fail(error)
  }
}
async function save() {
  try {
    const name = await api.export('scan')
    if (name) toast.success(`Saved ${name}`)
  } catch (error) {
    fail(error)
  }
}
async function copy(path: string) {
  await navigator.clipboard.writeText(path)
  toast.success('Path copied')
}

const query = ref('')
const found = shallowRef<Entry[]>()
watchDebounced(
  query,
  async (text) => {
    found.value =
      text.trim() && finished.value
        ? await api.search(text).catch(() => [])
        : undefined
  },
  { debounce: 200 },
)

const crumbs = computed(() => {
  const root = scan.value?.root ?? ''
  const path = listing.value?.path ?? root
  const slash = info.value?.system === 'windows' ? '\\' : '/'
  const parts = path.slice(root.length).split(slash).filter(Boolean)
  const base = root.endsWith(slash) ? root.slice(0, -1) : root
  return [
    { name: root, path: root },
    ...parts.map((name, i) => ({
      name,
      path: [base, ...parts.slice(0, i + 1)].join(slash),
    })),
  ]
})

const map = ref<HTMLElement>()
const { width, height } = useElementSize(map)
const colors = ['--chart-3', '--chart-1', '--chart-2', '--chart-4', '--chart-5']
const boxes = computed(() => {
  const list = listing.value
  if (!list) return []
  const top: (Entry & { rest?: boolean })[] = list.entries.slice(0, 40)
  const rest = list.size - top.reduce((sum, e) => sum + e.size, 0)
  if (rest > 0)
    top.push({
      name: 'Everything else',
      path: '',
      size: rest,
      files: 0,
      folder: false,
      modified: 0,
      unreadable: false,
      rest: true,
    })
  return treemap(top, (e) => e.size, width.value, height.value)
})

const columns: ColumnDef<Entry>[] = [
  {
    id: 'name',
    header: 'Name',
    size: 130,
    accessorKey: 'name',
    meta: { grow: true },
  },
  {
    id: 'size',
    header: 'Size',
    size: 96,
    accessorKey: 'size',
    sortDescFirst: true,
    meta: { right: true },
    cell: ({ row }) => bytes(row.original.size),
  },
  {
    id: 'share',
    header: 'Share',
    size: 76,
    accessorKey: 'size',
    sortDescFirst: true,
    meta: { right: true },
    cell: ({ row }) =>
      percent((100 * row.original.size) / (listing.value?.size || 1), 1),
  },
  {
    id: 'files',
    header: 'Files',
    size: 76,
    accessorKey: 'files',
    sortDescFirst: true,
    meta: { right: true },
    cell: ({ row }) => number(row.original.files),
  },
]
const selected = ref<string>()
const entries = computed(() => found.value ?? listing.value?.entries ?? [])
function pick(entry: Entry, now: boolean) {
  if (now && entry.folder && selected.value === entry.path)
    void open(entry.path)
  selected.value = entry.path
}

const lists = computed(() => [
  {
    id: 'files',
    title: 'Largest files',
    rows: findings.value?.largestFiles ?? [],
    note: '',
  },
  {
    id: 'folders',
    title: 'Largest folders',
    rows: findings.value?.largestFolders ?? [],
    note: '',
  },
  {
    id: 'old',
    title: 'Large and old',
    rows: findings.value?.oldFiles ?? [],
    note: 'Files over 50 MiB that haven’t changed for a year.',
  },
])
const listed = ref('files')
const chosen = computed(() => lists.value.find((l) => l.id === listed.value)!)

async function findDuplicates() {
  try {
    await api.startDuplicates()
    duplicates.value = await api.duplicates()
  } catch (error) {
    fail(error)
  }
}
const wasted = computed(
  () => duplicates.value?.groups.reduce((sum, g) => sum + g.wasted, 0) ?? 0,
)

const before = ref('')
const after = ref('')
const changes = shallowRef<Change[]>()
const comparable = computed(() =>
  saved.value.filter((s) => s.root === scan.value?.root),
)
async function compare() {
  try {
    changes.value = await api.compare(before.value, after.value)
  } catch (error) {
    fail(error)
  }
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Disk"
      description="See what takes up space. Sysvira only reads, and never deletes or moves anything."
    >
      <template v-if="finished">
        <Button variant="outline" size="sm" @click="save"
          ><Download aria-hidden="true" />Export</Button
        >
        <Button size="sm" @click="choose"
          ><FolderSearch aria-hidden="true" />Scan a folder</Button
        >
      </template>
      <Button
        v-if="running"
        variant="outline"
        size="sm"
        @click="api.cancelScan()"
        ><Square aria-hidden="true" />Stop scan</Button
      >
    </PageHeader>

    <Card v-if="running && scan" class="max-w-3xl" aria-live="polite">
      <CardContent class="flex flex-col gap-4">
        <div>
          <h2 class="font-medium">Scanning {{ scan.root }}</h2>
          <p class="truncate text-xs text-muted-foreground">
            {{ scan.progress.current }}
          </p>
        </div>
        <Progress
          :model-value="null"
          aria-label="Scan in progress"
          class="animate-pulse"
        />
        <dl class="grid grid-cols-4 gap-4">
          <div
            v-for="[name, value] in [
              ['Found', bytes(scan.progress.bytes)],
              ['Files', number(scan.progress.files)],
              ['Folders', number(scan.progress.folders)],
              ['Skipped', number(scan.progress.skipped)],
            ]"
            :key="name"
          >
            <dt class="text-xs text-muted-foreground">{{ name }}</dt>
            <dd class="tabular text-lg font-semibold">{{ value }}</dd>
          </div>
        </dl>
      </CardContent>
    </Card>

    <template v-else-if="!finished">
      <div class="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
        <button
          v-for="volume in overview?.volumes ?? []"
          :key="volume.name"
          type="button"
          class="flex flex-col gap-3 rounded-xl bg-card p-4 text-left ring-1 ring-foreground/10 outline-none hover:ring-primary focus-visible:ring-2 focus-visible:ring-ring"
          @click="
            start(volume.name.endsWith(':') ? volume.name + '\\' : volume.name)
          "
        >
          <span class="flex items-center gap-2"
            ><HardDrive
              class="size-4 text-muted-foreground"
              aria-hidden="true"
            /><span class="truncate font-medium">{{ volume.name }}</span
            ><span class="ml-auto text-xs text-muted-foreground">{{
              volume.type
            }}</span></span
          >
          <Meter
            :value="
              volume.usage.total
                ? (100 * volume.usage.used) / volume.usage.total
                : null
            "
            :label="`${volume.name} used`"
            tone="var(--chart-4)"
          />
          <span class="tabular text-xs text-muted-foreground"
            >{{ bytes(volume.usage.used) }} of
            {{ bytes(volume.usage.total) }} used<template
              v-if="volume.inodes != null"
            >
              · {{ percent(volume.inodes) }} of inodes</template
            ></span
          >
          <StatusNote :status="volume.status" compact />
        </button>
      </div>
      <EmptyState
        :icon="FolderSearch"
        title="Scan a drive or folder"
        text="Pick a volume above, your home folder, or any other folder."
      >
        <div class="flex gap-2">
          <Button @click="choose"
            ><FolderOpen aria-hidden="true" />Choose folder</Button
          >
          <Button v-if="info?.home" variant="outline" @click="start(info.home)"
            ><Home aria-hidden="true" />Home folder</Button
          >
        </div>
        <Label class="font-normal"
          ><Checkbox v-model="cross" />Include other drives mounted
          inside</Label
        >
      </EmptyState>
    </template>

    <Tabs v-else v-model="tab" class="min-h-0 flex-1 gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <TabsList>
          <TabsTrigger value="browse">Browse</TabsTrigger>
          <TabsTrigger value="largest">Largest</TabsTrigger>
          <TabsTrigger value="types">File types</TabsTrigger>
          <TabsTrigger value="duplicates">Duplicates</TabsTrigger>
          <TabsTrigger value="cleanup">Leftovers</TabsTrigger>
          <TabsTrigger value="history">History</TabsTrigger>
        </TabsList>
        <p class="tabular ml-auto text-xs text-muted-foreground">
          {{ bytes(scan?.progress.bytes) }} in
          {{ number(scan?.progress.files) }} files, scanned in
          {{
            (scan?.progress.millis ?? 0) < 1000
              ? 'less than a second'
              : duration((scan?.progress.millis ?? 0) / 1000)
          }}<template v-if="scan?.progress.skipped">
            · {{ number(scan.progress.skipped) }} skipped, no access</template
          ><template v-if="scan?.state === 'cancelled'">
            · stopped early, sizes are partial</template
          >
        </p>
      </div>

      <TabsContent value="browse" class="flex min-h-0 flex-1 flex-col gap-3">
        <div class="flex items-center gap-3">
          <nav aria-label="Folder path" class="min-w-0 flex-1">
            <ol class="flex flex-wrap items-center gap-0.5">
              <li
                v-for="(crumb, index) in crumbs"
                :key="crumb.path"
                class="flex min-w-0 items-center"
              >
                <ChevronRight
                  v-if="index"
                  class="size-3.5 text-muted-foreground"
                  aria-hidden="true"
                />
                <Button
                  variant="ghost"
                  size="xs"
                  class="max-w-56"
                  :aria-current="
                    index === crumbs.length - 1 ? 'page' : undefined
                  "
                  @click="open(crumb.path)"
                  ><span class="truncate">{{ crumb.name }}</span></Button
                >
              </li>
            </ol>
          </nav>
          <SearchBox
            v-model="query"
            label="Search this scan"
            placeholder="Search this scan"
          />
        </div>
        <div
          v-if="listing"
          class="grid min-h-0 flex-1 grid-cols-[minmax(0,3fr)_minmax(0,2fr)] gap-3"
        >
          <div
            ref="map"
            class="relative min-h-0 overflow-hidden rounded-xl bg-muted"
            role="group"
            aria-label="Treemap of this folder. The table next to it lists the same items."
          >
            <component
              :is="box.item.folder ? 'button' : 'div'"
              v-for="(box, index) in boxes"
              :key="box.item.path || index"
              :type="box.item.folder ? 'button' : undefined"
              :title="`${box.item.name}, ${bytes(box.item.size)}`"
              :aria-label="
                box.item.folder
                  ? `${box.item.name} ${bytes(box.item.size)}, open folder`
                  : undefined
              "
              class="absolute flex flex-col items-start overflow-hidden border border-card p-1.5 text-left text-xs text-foreground outline-none focus-visible:z-10 focus-visible:ring-2 focus-visible:ring-ring"
              :class="
                box.item.folder ? 'cursor-pointer hover:brightness-110' : ''
              "
              :style="{
                left: `${box.x}px`,
                top: `${box.y}px`,
                width: `${box.width}px`,
                height: `${box.height}px`,
                background: box.item.rest
                  ? 'var(--secondary)'
                  : `color-mix(in oklab, var(${colors[index % 5]}) ${box.item.folder ? 32 : 16}%, var(--card))`,
              }"
              @click="box.item.folder && open(box.item.path)"
            >
              <template v-if="box.width > 56 && box.height > 34">
                <span class="block max-w-full truncate font-medium">{{
                  box.item.name + ' '
                }}</span>
                <span class="tabular block truncate">{{
                  bytes(box.item.size)
                }}</span>
              </template>
            </component>
            <p v-if="!boxes.length" class="p-4 text-muted-foreground">
              This folder has no files with a size.
            </p>
          </div>
          <DataTable
            label="Folder contents"
            :rows="entries"
            :columns="columns"
            :row-key="(e) => e.path"
            :selected="selected"
            :sort="[{ id: 'size', desc: true }]"
            @select="pick"
          >
            <template #empty
              ><EmptyState
                :icon="SearchX"
                title="Nothing here"
                text="No files or folders match."
            /></template>
          </DataTable>
        </div>
      </TabsContent>

      <TabsContent value="largest" class="flex min-h-0 flex-1 flex-col gap-3">
        <div class="flex items-center gap-3">
          <Button
            v-for="list in lists"
            :key="list.id"
            size="sm"
            :variant="listed === list.id ? 'secondary' : 'ghost'"
            :aria-pressed="listed === list.id"
            @click="listed = list.id"
            >{{ list.title }}</Button
          >
          <span class="text-xs text-muted-foreground">{{ chosen.note }}</span>
        </div>
        <ul
          v-if="chosen.rows.length"
          class="min-h-0 flex-1 overflow-auto rounded-xl bg-card px-4 ring-1 ring-foreground/10"
          tabindex="0"
          :aria-label="chosen.title"
        >
          <li
            v-for="entry in chosen.rows"
            :key="entry.path"
            class="flex items-center gap-3 border-b border-border/50 py-2"
          >
            <component
              :is="entry.folder ? Folder : File"
              class="size-4 shrink-0 text-muted-foreground"
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1"
              ><span class="block truncate font-medium">{{ entry.name }}</span
              ><span class="block truncate text-xs text-muted-foreground">{{
                entry.path
              }}</span></span
            >
            <span
              v-if="entry.modified"
              class="tabular hidden text-xs text-muted-foreground lg:inline"
              >Changed {{ dateTime(entry.modified) }}</span
            >
            <span class="tabular w-20 text-right font-medium">{{
              bytes(entry.size)
            }}</span>
            <Button
              variant="ghost"
              size="icon-sm"
              :aria-label="`Copy path of ${entry.name}`"
              @click="copy(entry.path)"
              ><Copy aria-hidden="true"
            /></Button>
          </li>
        </ul>
        <EmptyState
          v-else
          :icon="SearchX"
          title="Nothing to show"
          text="This scan found no matching items."
        />
      </TabsContent>

      <TabsContent value="types" class="min-h-0 flex-1 overflow-auto">
        <ul
          class="grid gap-x-8 rounded-xl bg-card p-4 ring-1 ring-foreground/10 md:grid-cols-2"
        >
          <li
            v-for="kind in findings?.kinds.slice(0, 40)"
            :key="kind.extension"
            class="flex items-center gap-3 py-1.5"
          >
            <span class="w-28 shrink-0 truncate font-medium">{{
              kind.extension === 'none' ? 'No extension' : kind.extension
            }}</span>
            <Meter
              :value="(100 * kind.bytes) / (scan?.progress.bytes || 1)"
              :label="`${kind.extension} share`"
              tone="var(--chart-4)"
              :warn-at="101"
            />
            <span class="tabular w-20 shrink-0 text-right">{{
              bytes(kind.bytes)
            }}</span>
            <span
              class="tabular w-20 shrink-0 text-right text-xs text-muted-foreground"
              >{{ number(kind.files) }}
              {{ kind.files === 1 ? 'file' : 'files' }}</span
            >
          </li>
        </ul>
      </TabsContent>

      <TabsContent
        value="duplicates"
        class="flex min-h-0 flex-1 flex-col gap-3"
      >
        <EmptyState
          v-if="
            duplicates?.state === 'idle' || duplicates?.state === 'cancelled'
          "
          :icon="Copy"
          title="Find identical files"
          text="Sysvira compares the contents of files over 1 MiB. This can take a while on slow drives."
        >
          <Button @click="findDuplicates">Find duplicates</Button>
        </EmptyState>
        <div
          v-else-if="duplicates?.state === 'running'"
          class="flex max-w-xl flex-col gap-3"
          aria-live="polite"
        >
          <p>
            Compared {{ number(duplicates.done) }} of
            {{ number(duplicates.total) }} possible files
          </p>
          <Progress
            :model-value="
              duplicates.total ? (100 * duplicates.done) / duplicates.total : 0
            "
            aria-label="Files compared"
          />
          <Button
            variant="outline"
            size="sm"
            class="self-start"
            @click="api.cancelDuplicates()"
            ><Square aria-hidden="true" />Stop</Button
          >
        </div>
        <template v-else-if="duplicates">
          <p>
            {{
              duplicates.groups.length
                ? `${bytes(wasted)} is used by extra copies in ${duplicates.groups.length} ${duplicates.groups.length === 1 ? 'group' : 'groups'}.`
                : 'No identical files over 1 MiB.'
            }}
          </p>
          <ul
            v-if="duplicates.groups.length"
            class="flex min-h-0 flex-1 flex-col gap-3 overflow-auto"
            tabindex="0"
            aria-label="Duplicate files"
          >
            <li
              v-for="group in duplicates.groups"
              :key="group.paths[0]"
              class="rounded-xl bg-card p-3 ring-1 ring-foreground/10"
            >
              <p class="tabular font-medium">
                {{ group.paths.length }} copies of {{ bytes(group.size) }}
              </p>
              <ul>
                <li
                  v-for="path in group.paths"
                  :key="path"
                  class="flex items-center gap-2"
                >
                  <span
                    class="min-w-0 flex-1 truncate text-xs text-muted-foreground"
                    >{{ path }}</span><Button
                    variant="ghost"
                    size="icon-xs"
                    aria-label="Copy path"
                    @click="copy(path)"
                    ><Copy aria-hidden="true"
                  /></Button>
                </li>
              </ul>
            </li>
          </ul>
        </template>
      </TabsContent>

      <TabsContent
        value="cleanup"
        class="grid min-h-0 flex-1 grid-cols-2 gap-4"
      >
        <section
          v-for="[title, rows, none] in [
            ['Empty folders', findings?.emptyFolders, 'No empty folders.'],
            [
              'Broken links',
              findings?.brokenLinks,
              'No links to missing files.',
            ],
          ] as [string, string[] | undefined, string][]"
          :key="title"
          class="flex min-h-0 flex-col gap-2 rounded-xl bg-card p-4 ring-1 ring-foreground/10"
        >
          <h2 class="font-medium">
            {{ title }}
            <span class="tabular text-muted-foreground">{{
              rows?.length ?? 0
            }}</span>
          </h2>
          <ul
            v-if="rows?.length"
            class="min-h-0 overflow-auto"
            tabindex="0"
            :aria-label="title"
          >
            <li
              v-for="path in rows"
              :key="path"
              class="flex items-center gap-2"
            >
              <span class="min-w-0 flex-1 truncate text-xs">{{
                path
              }}</span><Button
                variant="ghost"
                size="icon-xs"
                aria-label="Copy path"
                @click="copy(path)"
                ><Copy aria-hidden="true"
              /></Button>
            </li>
          </ul>
          <p v-else class="text-muted-foreground">{{ none }}</p>
        </section>
      </TabsContent>

      <TabsContent value="history" class="flex min-h-0 flex-1 flex-col gap-3">
        <EmptyState
          v-if="comparable.length < 2"
          :icon="FolderSearch"
          title="Compare two scans"
          text="Scan this folder again later to see what grew. Finished scans are saved on this computer."
        />
        <template v-else>
          <div class="flex items-center gap-2">
            <template
              v-for="[label, model] in [
                ['Earlier scan', 'before'],
                ['Later scan', 'after'],
              ]"
              :key="model"
            >
              <Select
                :model-value="model === 'before' ? before : after"
                @update:model-value="
                  (v) =>
                    model === 'before'
                      ? (before = String(v))
                      : (after = String(v))
                "
              >
                <SelectTrigger class="w-60 bg-card" :aria-label="label"
                  ><SelectValue :placeholder="label"
                /></SelectTrigger>
                <SelectContent
                  ><SelectItem
                    v-for="item in comparable"
                    :key="item.id"
                    :value="item.id"
                    >{{ dateTime(item.time) }},
                    {{ bytes(item.bytes) }}</SelectItem
                  ></SelectContent
                >
              </Select>
            </template>
            <Button
              :disabled="!before || !after || before === after"
              @click="compare"
              >Compare</Button
            >
          </div>
          <p v-if="changes && !changes.length" class="text-muted-foreground">
            Nothing changed in the upper folders.
          </p>
          <ul
            v-if="changes?.length"
            class="min-h-0 flex-1 overflow-auto rounded-xl bg-card px-4 ring-1 ring-foreground/10"
            tabindex="0"
            aria-label="Changes"
          >
            <li
              v-for="change in changes"
              :key="change.folder"
              class="flex gap-3 border-b border-border/50 py-2"
            >
              <span class="min-w-0 flex-1 truncate">{{ change.folder }}</span>
              <span class="text-muted-foreground">{{ change.state }}</span>
              <span
                class="tabular w-24 text-right font-medium"
                :class="change.delta > 0 ? 'text-warning' : 'text-success'"
                >{{ change.delta > 0 ? '+' : ''
                }}{{ bytes(change.delta) }}</span
              >
            </li>
          </ul>
        </template>
      </TabsContent>
    </Tabs>
  </div>
</template>
