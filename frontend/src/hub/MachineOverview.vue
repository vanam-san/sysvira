<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import Meter from '@/components/Meter.vue'
import Segmented from '@/components/Segmented.vue'
import StackChart from '@/components/StackChart.vue'
import StatusNote from '@/components/StatusNote.vue'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { fail } from '@/lib/ui'
import {
  bytes,
  capital,
  duration,
  missing,
  number,
  percent,
  rate,
} from '@/lib/format'
import { hub, type AppUse, type History, type MachineDetail } from './api'
import { add, colours } from './format'

const props = defineProps<{ data: MachineDetail }>()
const range = defineModel<string>('range', { required: true })
const ranges = [
  { value: '1h', label: '1 hour' },
  { value: '24h', label: '24 hours' },
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
]
const words: Record<string, string> = {
  '1h': 'the last hour',
  '24h': 'the last 24 hours',
  '7d': 'the last 7 days',
  '30d': 'the last 30 days',
}
const history = computed(() => props.data.history)
const info = computed(() => props.data.machine.info)
const pick = colours()
const colors = computed(() => pick(history.value.apps.map((a) => a.name)))

type Field = 'cpu' | 'memory' | 'network' | 'disk'
const totals = (h: History): Record<Field, (number | null)[]> => ({
  cpu: h.cpu,
  memory: h.memory,
  network: h.down.map((d, i) => add(d, h.up[i])),
  disk: h.read.map((r, i) => add(r, h.write[i])),
})
function bands(field: Field, color: string) {
  const total = totals(history.value)[field]
  const split = history.value.apps.some((a) => a[field].some((v) => v != null))
  if (!split) return [{ name: 'Total', color, values: total }]
  return history.value.apps.map((a) => ({
    name: a.name,
    color: colors.value[a.name],
    values: a[field],
  }))
}
// Long ranges end with an average, so headings use the latest reading.
const now = computed(() => {
  const { online, last } = props.data.machine
  return online ? last : undefined
})
const sum = (a?: number | null, b?: number | null) => add(a ?? null, b ?? null)
const graphs = computed(() => {
  const h = history.value
  const traffic = info.value.statuses.traffic
  return [
    {
      title: 'CPU',
      now: percent(now.value?.cpu),
      sub: `${info.value.cores} cores`,
      bands: bands('cpu', '--chart-1'),
      format: percent,
      max: 100,
    },
    {
      title: 'Memory',
      now: bytes(now.value?.mem),
      sub: `of ${bytes(h.total)}`,
      bands: bands('memory', '--chart-2'),
      format: bytes,
      max: h.total ?? undefined,
    },
    {
      title: 'Network',
      now: rate(sum(now.value?.dn, now.value?.up)),
      sub: `${rate(now.value?.dn)} down, ${rate(now.value?.up)} up`,
      bands: bands('network', '--chart-3'),
      format: rate,
      status:
        props.data.machine.shares.apps && traffic?.state !== 'available'
          ? traffic
          : undefined,
    },
    {
      title: 'Disk activity',
      now: rate(sum(now.value?.rd, now.value?.wr)),
      sub: `${rate(now.value?.rd)} read, ${rate(now.value?.wr)} write`,
      bands: bands('disk', '--chart-4'),
      format: rate,
    },
  ]
})

const uses = computed(() => props.data.machine.last?.apps ?? [])
const order = ref<Field>('cpu')
const rows = computed(() =>
  uses.value
    .slice()
    .sort(
      (a, b) =>
        Number(a.name === 'Other') - Number(b.name === 'Other') ||
        (b[order.value] ?? -1) - (a[order.value] ?? -1),
    ),
)
const heads: [Field, string][] = [
  ['cpu', 'CPU'],
  ['memory', 'Memory'],
  ['network', 'Network'],
  ['disk', 'Disk'],
]

const chosen = ref<AppUse>()
const single = shallowRef<History>()
watch([() => chosen.value?.name, range, history], async () => {
  if (!chosen.value) return (single.value = undefined)
  const name = chosen.value.name
  try {
    const now = await hub.machine(props.data.machine.id, range.value, name)
    if (chosen.value?.name === name) single.value = now.history
  } catch (error) {
    fail(error)
  }
})
const one = computed(() =>
  chosen.value
    ? heads.map(([field, title]) => ({
        title,
        values:
          single.value?.apps[0]?.[field] ??
          single.value?.times.map(() => null) ??
          [],
        color: colors.value[chosen.value!.name] ?? '--chart-1',
        format: { cpu: percent, memory: bytes, network: rate, disk: rate }[
          field
        ],
      }))
    : [],
)

const system = computed(() => {
  const i = info.value
  const rows: [string, string][] = [
    ['System', props.data.machine.os],
    ['Kernel', i.kernel || missing],
    ['Architecture', i.arch],
    ['Up for', duration(props.data.machine.uptime)],
    ['Processes', number(i.processes)],
  ]
  if (i.load.length)
    rows.push(['Load', i.load.map((v) => v.toFixed(2)).join('  ')])
  if (i.swap?.total)
    rows.push(['Swap', `${bytes(i.swap.used)} of ${bytes(i.swap.total)}`])
  if (i.services)
    rows.push(['Services', `${i.services.running} of ${i.services.total} run`])
  const address = i.interfaces.filter((n) => n.up && n.addresses.length)
  if (address.length)
    rows.push([
      'Addresses',
      address.map((n) => `${n.name} ${n.addresses[0]}`).join(', '),
    ])
  return rows
})
const hardware = computed(() => {
  const i = info.value
  const rows: [string, string][] = i.sensors.map((s) => [
    s.name,
    s.kind === 'temperature' ? `${s.value} °C` : `${s.value} rpm`,
  ])
  for (const g of i.gpus)
    rows.push([
      g.name,
      [percent(g.percent), g.temperature && `${g.temperature} °C`]
        .filter(Boolean)
        .join(', '),
    ])
  for (const d of i.disks) rows.push([d.name, capital(d.health)])
  if (i.battery.present)
    rows.push([
      'Battery',
      `${percent(i.battery.percent)}${i.battery.pluggedIn ? ', charging' : ''}`,
    ])
  return rows
})
const volumes = computed(() => info.value.volumes.filter((v) => v.usage.total))
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="flex flex-wrap items-center gap-x-5 gap-y-2">
      <ul
        v-if="history.apps.length"
        class="mr-auto flex flex-wrap gap-x-4 gap-y-1 text-[0.8125rem]"
        aria-label="Colours of apps in the graphs"
      >
        <li
          v-for="app in history.apps"
          :key="app.name"
          class="flex items-center gap-1.5"
        >
          <span
            class="size-2.5 rounded-[3px]"
            :style="{ background: `var(${colors[app.name]})` }"
            aria-hidden="true"
          />{{ app.name }}
        </li>
      </ul>
      <p v-else class="mr-auto text-[0.8125rem] text-muted-foreground">
        This machine doesn’t share app names, so graphs show totals.
      </p>
      <Segmented
        v-model="range"
        label="Time range"
        :options="ranges"
        class="max-w-full flex-wrap"
      />
    </div>
    <div class="grid gap-4 xl:grid-cols-2">
      <Card v-for="graph in graphs" :key="graph.title" class="min-w-0 gap-2">
        <CardHeader>
          <CardTitle class="flex flex-wrap items-baseline gap-x-2">
            <h2>{{ graph.title }}</h2>
            <span class="tabular">{{ graph.now }}</span>
            <span class="text-xs font-normal text-muted-foreground">{{
              graph.sub
            }}</span>
          </CardTitle>
        </CardHeader>
        <CardContent class="flex flex-col gap-2">
          <StackChart
            :times="history.times"
            :bands="graph.bands"
            :format="graph.format"
            :max="graph.max"
            group="machine"
            :label="`${graph.title} in ${words[range]}`"
          />
          <StatusNote v-if="graph.status" :status="graph.status" compact />
        </CardContent>
      </Card>
    </div>
    <Card v-if="uses.length" class="gap-2">
      <CardHeader class="flex flex-wrap items-center gap-3">
        <CardTitle class="mr-auto"><h2>Apps right now</h2></CardTitle>
        <Segmented
          v-model="order"
          label="Sort apps by"
          :options="heads.map(([value, label]) => ({ value, label }))"
        />
      </CardHeader>
      <CardContent
        class="overflow-x-auto outline-none focus-visible:ring-2 focus-visible:ring-ring"
        tabindex="0"
        role="region"
        aria-label="Apps right now"
      >
        <table class="tabular w-full min-w-xl text-right">
          <thead class="text-xs text-muted-foreground">
            <tr class="border-b *:h-9 *:font-medium">
              <th scope="col" class="text-left">App</th>
              <th v-for="[field, title] in heads" :key="field" scope="col">
                {{ title }}
              </th>
              <th scope="col">Processes</th>
              <th scope="col">Connections</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="app in rows"
              :key="app.name"
              class="border-b border-border/50 last:border-0 *:h-(--row)"
            >
              <th scope="row" class="text-left font-medium">
                <span class="flex items-center gap-2"
                  ><span
                    class="size-2.5 shrink-0 rounded-[3px]"
                    :style="{
                      background: `var(${colors[app.name] ?? '--app-other'})`,
                    }"
                    aria-hidden="true"
                  /><span v-if="app.name === 'Other'">Other</span
                  ><button
                    v-else
                    type="button"
                    class="rounded underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring"
                    @click="chosen = app"
                  >
                    {{ app.name }}
                  </button></span
                >
              </th>
              <td>{{ percent(app.cpu, 1) }}</td>
              <td>{{ bytes(app.memory) }}</td>
              <td>{{ rate(app.network) }}</td>
              <td>{{ rate(app.disk) }}</td>
              <td>{{ app.processes || missing }}</td>
              <td>{{ app.connections }}</td>
            </tr>
          </tbody>
        </table>
      </CardContent>
    </Card>
    <div class="grid gap-4 lg:grid-cols-3">
      <Card class="gap-3">
        <CardHeader
          ><CardTitle><h2>Drives</h2></CardTitle></CardHeader
        >
        <CardContent class="flex flex-col gap-3">
          <div v-for="v in volumes" :key="v.name">
            <p class="mb-1.5 flex justify-between gap-3">
              <span class="truncate font-medium">{{ v.name }}</span><span
                class="tabular shrink-0 text-muted-foreground"
                >{{ bytes(v.usage.used) }} of {{ bytes(v.usage.total) }}</span
              >
            </p>
            <Meter
              :value="(100 * v.usage.used) / v.usage.total"
              :label="v.name"
              tone="var(--chart-4)"
            />
          </div>
          <StatusNote :status="info.statuses.volumes" compact />
        </CardContent>
      </Card>
      <Card
        v-for="[title, list] in [
          ['System', system],
          ['Hardware', hardware],
        ] as const"
        :key="title"
        class="gap-3"
      >
        <CardHeader
          ><CardTitle
            ><h2>{{ title }}</h2></CardTitle
          ></CardHeader
        >
        <CardContent>
          <dl
            v-if="list.length"
            class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2"
          >
            <template v-for="([name, value], i) in list" :key="i"
              ><dt class="text-muted-foreground">{{ name }}</dt>
              <dd class="tabular min-w-0 text-right break-words">
                {{ value }}
              </dd></template
            >
          </dl>
          <p v-else class="text-muted-foreground">
            This machine reports no sensors.
          </p>
        </CardContent>
      </Card>
    </div>
    <Sheet
      :open="!!chosen"
      @update:open="(on: boolean) => !on && (chosen = undefined)"
    >
      <SheetContent v-if="chosen" class="w-full overflow-auto sm:max-w-xl">
        <SheetHeader
          ><SheetTitle>{{ chosen.name }}</SheetTitle
          ><SheetDescription
            >On {{ data.machine.name }}, {{ words[range] }}. Command lines are
            never sent to the hub.</SheetDescription
          ></SheetHeader
        >
        <div class="flex flex-col gap-5 px-4 pb-6">
          <section v-for="graph in one" :key="graph.title">
            <h3 class="mb-1 flex justify-between font-medium">
              {{ graph.title
              }}<span class="tabular">{{
                graph.format(graph.values.at(-1) ?? null)
              }}</span>
            </h3>
            <StackChart
              v-if="single"
              :times="single.times"
              :bands="[
                { name: chosen.name, color: graph.color, values: graph.values },
              ]"
              :format="graph.format"
              :height="110"
              group="app"
              :label="`${chosen.name}: ${graph.title}`"
            />
          </section>
        </div>
      </SheetContent>
    </Sheet>
  </div>
</template>
