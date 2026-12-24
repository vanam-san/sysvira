<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useIntervalFn } from '@vueuse/core'
import { Eye } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import LineChart from '@/components/LineChart.vue'
import StatusNote from '@/components/StatusNote.vue'
import {
  api,
  type ProcessDetail,
  type ProcessRow,
  type Status,
} from '@/lib/api'
import {
  bytes,
  capital,
  dateTime,
  missing,
  number,
  percent,
  rate,
  shortDate,
} from '@/lib/format'
import { fail } from '@/lib/store'

const props = defineProps<{
  row?: ProcessRow
  running: boolean
  pinned: boolean
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ pin: [name: string] }>()

const detail = ref<ProcessDetail>()
const command = ref<{ text: string; status: Status }>()
const id = computed(() =>
  props.row ? `${props.row.pid}-${props.row.started}` : '',
)

async function load() {
  const row = props.row
  if (!row || !open.value || !props.running) return
  const wanted = id.value
  try {
    const next = await api.inspect(row.pid, row.started)
    if (wanted === id.value && next.available) detail.value = next
  } catch {
    // The next tick tries again. The app shell reports lost connections.
  }
}
watch([id, open], ([now], [before]) => {
  if (now !== before) {
    detail.value = undefined
    command.value = undefined
  }
  void load()
})
useIntervalFn(load, 3000)

async function reveal() {
  if (!props.row) return
  try {
    command.value = await api.commandLine(props.row.pid, props.row.started)
  } catch (error) {
    fail(error)
  }
}

const times = computed(() =>
  (detail.value?.cpuHistory ?? []).map(
    (_, i, all) => Date.now() - (all.length - 1 - i) * 3000,
  ),
)
const facts = computed(() => {
  const r = props.row
  if (!r) return []
  return [
    ['CPU', percent(r.cpu, 1)],
    ['Memory', bytes(r.memory)],
    ['Disk read', rate(r.read)],
    ['Disk write', rate(r.write)],
    ['User', r.user || missing],
    ['Parent PID', String(r.parent)],
    ['Threads', String(r.threads)],
    ['Open files', number(detail.value?.openFileCount)],
    ['Started', r.started ? dateTime(r.started) : missing],
    ['State', capital(r.state)],
  ]
})
</script>

<template>
  <Sheet v-model:open="open">
    <SheetContent class="gap-0 overflow-y-auto sm:max-w-lg!">
      <template v-if="row">
        <SheetHeader class="pr-12">
          <SheetTitle class="flex items-center gap-2 text-base"
            ><span class="truncate">{{ row.name }}</span
            ><Badge v-if="!running" variant="outline">Exited</Badge></SheetTitle
          >
          <SheetDescription class="break-all"
            >PID {{ row.pid
            }}<template v-if="detail?.executable">
              · {{ detail.executable }}</template
            ></SheetDescription
          >
          <div class="flex gap-2 pt-1">
            <Button variant="outline" size="sm" @click="emit('pin', row.name)"
              ><slot name="pin-icon" />{{
                pinned ? 'Unpin' : 'Pin to top'
              }}</Button
            >
            <Button v-if="!command" variant="outline" size="sm" @click="reveal"
              ><Eye aria-hidden="true" />Show command line</Button
            >
          </div>
        </SheetHeader>
        <div class="flex flex-col gap-5 px-4 pb-6">
          <div v-if="command" class="flex flex-col gap-2">
            <code
              v-if="command.text"
              class="max-h-40 overflow-auto rounded-lg bg-muted p-3 font-mono text-xs break-all"
              tabindex="0"
              aria-label="Command line"
              >{{ command.text }}</code
            >
            <StatusNote :status="command.status" />
          </div>
          <dl class="grid grid-cols-2 gap-x-6">
            <div
              v-for="[name, value] in facts"
              :key="name"
              class="flex justify-between gap-3 border-b py-1.5"
            >
              <dt class="text-muted-foreground">{{ name }}</dt>
              <dd class="tabular truncate font-medium">{{ value }}</dd>
            </div>
          </dl>
          <template v-if="detail && detail.cpuHistory.length > 1">
            <LineChart
              :times="times"
              :lines="[
                { label: 'CPU', color: '--chart-1', values: detail.cpuHistory },
              ]"
              :format="(v) => percent(v, 1)"
              :height="70"
              label="CPU use of this process"
            />
            <LineChart
              :times="times"
              :lines="[
                {
                  label: 'Memory',
                  color: '--chart-2',
                  values: detail.memoryHistory,
                },
              ]"
              :format="bytes"
              :height="70"
              label="Memory use of this process"
            />
          </template>
          <Tabs v-if="detail" default-value="connections">
            <TabsList class="w-full">
              <TabsTrigger value="connections">Connections</TabsTrigger>
              <TabsTrigger value="files">Files</TabsTrigger>
              <TabsTrigger value="threads">Threads</TabsTrigger>
              <TabsTrigger value="events">Events</TabsTrigger>
            </TabsList>
            <TabsContent value="connections">
              <p
                v-if="!detail.connections.length"
                class="py-3 text-muted-foreground"
              >
                No open connections.
              </p>
              <ul v-else class="flex flex-col">
                <li
                  v-for="(c, i) in detail.connections"
                  :key="i"
                  class="flex justify-between gap-3 border-b py-1.5 text-xs"
                >
                  <span class="tabular min-w-0 break-all"
                    >{{ c.localIP }}:{{ c.localPort
                    }}<template v-if="c.remoteIP">
                      → {{ c.remoteIP }}:{{ c.remotePort }}</template
                    ></span
                  >
                  <span class="shrink-0 text-muted-foreground"
                    >{{ c.protocol.toUpperCase() }} {{ c.state }}</span
                  >
                </li>
              </ul>
            </TabsContent>
            <TabsContent value="files">
              <StatusNote :status="detail.fileStatus" class="mb-2" />
              <ul class="flex flex-col">
                <li
                  v-for="file in detail.files"
                  :key="file"
                  class="border-b py-1.5 text-xs break-all"
                >
                  {{ file }}
                </li>
              </ul>
              <dl v-if="detail.limits.length" class="mt-3 text-xs">
                <div
                  v-for="limit in detail.limits"
                  :key="limit.name"
                  class="flex justify-between py-1"
                >
                  <dt class="text-muted-foreground">Limit: {{ limit.name }}</dt>
                  <dd class="tabular">{{ limit.soft }} / {{ limit.hard }}</dd>
                </div>
              </dl>
            </TabsContent>
            <TabsContent value="threads">
              <StatusNote :status="detail.threadStatus" class="mb-2" />
              <ul class="flex flex-col">
                <li
                  v-for="thread in detail.threads"
                  :key="thread.id"
                  class="tabular flex justify-between border-b py-1.5 text-xs"
                >
                  <span>{{ thread.id }} {{ thread.name }}</span
                  ><span class="text-muted-foreground">{{
                    thread.cpuTime == null
                      ? missing
                      : `${thread.cpuTime.toFixed(1)} s`
                  }}</span>
                </li>
              </ul>
            </TabsContent>
            <TabsContent value="events">
              <p
                v-if="!detail.events.length"
                class="py-3 text-muted-foreground"
              >
                Nothing recorded for this process.
              </p>
              <ul v-else class="flex flex-col">
                <li
                  v-for="event in detail.events"
                  :key="event.id"
                  class="flex justify-between gap-3 border-b py-1.5 text-xs"
                >
                  <span>{{ event.title }}</span><span
                    class="tabular shrink-0 text-muted-foreground"
                    >{{ shortDate(event.time) }}</span
                  >
                </li>
              </ul>
            </TabsContent>
          </Tabs>
        </div>
      </template>
    </SheetContent>
  </Sheet>
</template>
