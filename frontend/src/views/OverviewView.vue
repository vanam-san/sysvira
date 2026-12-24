<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import {
  BatteryCharging,
  BatteryMedium,
  Fan,
  FileText,
  HeartPulse,
  LayoutGrid,
  Pause,
  Play,
  Thermometer,
} from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import EmptyState from '@/components/EmptyState.vue'
import LineChart from '@/components/LineChart.vue'
import Segmented from '@/components/Segmented.vue'
import Meter from '@/components/Meter.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusNote from '@/components/StatusNote.vue'
import { api, type Health, type Overview } from '@/lib/api'
import {
  bytes,
  capital,
  duration,
  missing,
  number,
  percent,
  rate,
} from '@/lib/format'
import {
  fail,
  go,
  openProcess,
  overview,
  poll,
  range,
  settings,
} from '@/lib/store'

const health = ref<Health>()
poll(
  async () => {
    health.value = await api.health()
  },
  () => 30_000,
)

const frozen = shallowRef<Overview>()
const data = computed(() => frozen.value ?? overview.value)
const span = computed({
  get: () => String(range.value),
  set: (value) => (range.value = Number(value)),
})
const cards = computed(() => settings.value?.dashboard ?? [])
const wide = new Set(['cpu', 'memory', 'network', 'disk'])
const share = (used: number, total: number) =>
  total ? (100 * used) / total : null
const memory = computed(() =>
  data.value?.memory
    ? share(data.value.memory.used, data.value.memory.total)
    : null,
)
const subtitle = computed(() => {
  const host = data.value?.host
  return host
    ? `${host.name} · ${host.os || host.system} · up ${duration(host.uptime)}`
    : 'Reading this computer'
})
const busiest = (rates: { name: string }[] | undefined) => rates?.[0]?.name
const titles: Record<string, string> = {
  cpu: 'CPU',
  memory: 'Memory',
  network: 'Network',
  disk: 'Disk activity',
  cores: 'CPU cores',
  volumes: 'Volumes',
  gpu: 'Graphics',
  sensors: 'Sensors',
  battery: 'Battery',
  top: 'Busiest processes',
  health: 'Disk health',
  containers: 'Containers',
}
const healthTone = {
  healthy: 'text-success',
  warning: 'text-warning',
  failing: 'text-destructive',
  unknown: 'text-muted-foreground',
}

async function report() {
  try {
    const name = await api.export('report-html')
    if (name) toast.success(`Saved ${name}`)
  } catch (error) {
    fail(error)
  }
}
</script>

<template>
  <div class="@container flex flex-col gap-4">
    <PageHeader title="Overview" :description="subtitle">
      <Segmented
        v-model="span"
        label="Chart history"
        :options="[
          { value: '1', label: '1 min' },
          { value: '5', label: '5 min' },
          { value: '15', label: '15 min' },
        ]"
      />
      <Button
        variant="outline"
        size="sm"
        @click="frozen = frozen ? undefined : overview"
        ><component :is="frozen ? Play : Pause" aria-hidden="true" />{{
          frozen ? 'Resume' : 'Pause'
        }}</Button
      >
      <Button variant="outline" size="sm" @click="report"
        ><FileText aria-hidden="true" />Save report</Button
      >
    </PageHeader>

    <div
      v-if="!data?.ready"
      role="status"
      class="grid grid-cols-2 gap-4"
      aria-busy="true"
      aria-label="Loading"
    >
      <Skeleton v-for="i in 4" :key="i" class="h-56 rounded-xl" />
    </div>
    <EmptyState
      v-else-if="!cards.length"
      :icon="LayoutGrid"
      title="Your dashboard is empty"
      text="Choose which cards to show here."
    >
      <Button variant="outline" @click="go('settings')">Open settings</Button>
    </EmptyState>

    <div v-else class="grid grid-cols-2 gap-4 @3xl:grid-cols-4">
      <Card
        v-for="card in cards"
        :key="card"
        class="min-w-0"
        :class="
          wide.has(card) || card === 'top' || card === 'containers'
            ? 'col-span-2'
            : 'col-span-1'
        "
      >
        <CardHeader class="min-h-6 items-center">
          <CardTitle>
            <h2 class="text-[0.8125rem] font-medium text-muted-foreground">
              {{ titles[card] }}
            </h2>
          </CardTitle>
          <CardAction
            v-if="card === 'cpu' && data.load.length"
            class="tabular text-xs text-muted-foreground"
            >Load
            {{ data.load.map((l) => l.toFixed(2)).join(' · ') }}</CardAction
          >
          <CardAction
            v-if="card === 'network' && busiest(data.networks)"
            class="text-xs text-muted-foreground"
            >Busiest: {{ busiest(data.networks) }}</CardAction
          >
          <CardAction
            v-if="card === 'disk' && busiest(data.disks)"
            class="text-xs text-muted-foreground"
            >Busiest: {{ busiest(data.disks) }}</CardAction
          >
        </CardHeader>
        <CardContent class="flex min-w-0 flex-1 flex-col gap-3">
          <template v-if="card === 'cpu'">
            <p class="flex items-baseline gap-2">
              <span class="tabular text-3xl font-semibold tracking-tight">{{
                percent(data.cpu)
              }}</span>
              <span class="text-muted-foreground"
                >{{ data.cores.length }} logical cores ·
                {{ number(data.processes) }} processes</span
              >
            </p>
            <LineChart
              :times="data.series.times"
              :lines="[
                { label: 'CPU', color: '--chart-1', values: data.series.cpu },
              ]"
              :format="percent"
              :max="100"
              :legend="false"
              :height="110"
              label="CPU use over the last minutes"
              axes
            />
            <StatusNote :status="data.statuses.cpu" compact />
          </template>

          <template v-else-if="card === 'memory'">
            <p class="flex items-baseline gap-2">
              <span class="tabular text-3xl font-semibold tracking-tight">{{
                percent(memory)
              }}</span>
              <span class="text-muted-foreground"
                >{{ bytes(data.memory?.used) }} of {{ bytes(data.memory?.total)
                }}<template v-if="data.swap?.total">
                  · swap {{ bytes(data.swap.used) }}</template
                ></span
              >
            </p>
            <LineChart
              :times="data.series.times"
              :lines="[
                {
                  label: 'Memory',
                  color: '--chart-2',
                  values: data.series.memory,
                },
              ]"
              :format="percent"
              :max="100"
              :legend="false"
              :height="110"
              label="Memory use over the last minutes"
              axes
            />
            <StatusNote :status="data.statuses.memory" compact />
          </template>

          <template v-else-if="card === 'network'">
            <LineChart
              :times="data.series.times"
              :lines="[
                { label: 'Down', color: '--chart-3', values: data.series.down },
                { label: 'Up', color: '--chart-1', values: data.series.up },
              ]"
              :format="rate"
              :height="125"
              label="Network traffic over the last minutes"
              axes
            />
            <StatusNote :status="data.statuses.network" compact />
          </template>

          <template v-else-if="card === 'disk'">
            <LineChart
              :times="data.series.times"
              :lines="[
                { label: 'Read', color: '--chart-4', values: data.series.read },
                {
                  label: 'Write',
                  color: '--chart-5',
                  values: data.series.write,
                },
              ]"
              :format="rate"
              :height="125"
              label="Disk activity over the last minutes"
              axes
            />
            <StatusNote :status="data.statuses.disk" compact />
          </template>

          <ul
            v-else-if="card === 'cores'"
            class="grid grid-cols-2 gap-x-4 gap-y-2"
          >
            <li
              v-for="(core, index) in data.cores"
              :key="index"
              class="flex items-center gap-2 text-xs"
            >
              <span class="tabular w-4 text-muted-foreground">{{ index }}</span>
              <Meter
                :value="core"
                :label="`Core ${index}`"
                tone="var(--chart-1)"
                :warn-at="101"
              />
              <span class="tabular w-8 text-right">{{ percent(core) }}</span>
            </li>
          </ul>

          <ul v-else-if="card === 'volumes'" class="flex flex-col gap-3">
            <li
              v-for="volume in data.volumes.slice(0, 6)"
              :key="volume.name"
              class="flex flex-col gap-1"
            >
              <div class="flex justify-between gap-2">
                <span class="truncate font-medium">{{ volume.name }}</span>
                <span class="tabular shrink-0 text-muted-foreground">{{
                  volume.usage.total
                    ? `${bytes(volume.usage.total - volume.usage.used)} free`
                    : missing
                }}</span>
              </div>
              <Meter
                :value="share(volume.usage.used, volume.usage.total)"
                :label="`${volume.name} used`"
                tone="var(--chart-4)"
              />
            </li>
            <StatusNote :status="data.statuses.volumes" compact />
          </ul>

          <template v-else-if="card === 'gpu'">
            <div
              v-for="gpu in data.hardware.gpus"
              :key="gpu.name"
              class="flex flex-col gap-2"
            >
              <p class="flex items-baseline justify-between gap-2">
                <span class="tabular text-2xl font-semibold tracking-tight">{{
                  percent(gpu.percent)
                }}</span>
                <span
                  v-if="gpu.temperature != null"
                  class="tabular text-muted-foreground"
                  >{{ gpu.temperature }} °C</span
                >
              </p>
              <Meter
                :value="gpu.percent"
                :label="`${gpu.name} use`"
                tone="var(--chart-5)"
                :warn-at="101"
              />
              <p class="text-xs text-muted-foreground">
                {{ gpu.name }}<br />{{
                  gpu.memory
                    ? `${bytes(gpu.memory.used)} of ${bytes(gpu.memory.total)} memory`
                    : 'Memory use unavailable'
                }}
              </p>
            </div>
            <StatusNote :status="data.hardware.statuses.gpu" compact />
          </template>

          <template v-else-if="card === 'sensors'">
            <ul class="flex flex-col gap-2">
              <li
                v-for="sensor in data.hardware.sensors.slice(0, 8)"
                :key="sensor.name"
                class="flex items-center gap-2"
              >
                <component
                  :is="sensor.kind === 'fan' ? Fan : Thermometer"
                  class="size-4 text-muted-foreground"
                  aria-hidden="true"
                />
                <span class="min-w-0 flex-1 truncate">{{ sensor.name }}</span>
                <span
                  class="tabular font-medium"
                  :class="
                    sensor.high > 0 &&
                    sensor.value >= sensor.high &&
                    'text-destructive'
                  "
                  >{{ Math.round(sensor.value) }}
                  {{ sensor.kind === 'fan' ? 'RPM' : '°C' }}</span
                >
              </li>
            </ul>
            <StatusNote :status="data.hardware.statuses.sensors" compact />
          </template>

          <template v-else-if="card === 'battery'">
            <template v-if="data.hardware.battery.present">
              <p class="flex items-center gap-2">
                <component
                  :is="
                    data.hardware.battery.charging
                      ? BatteryCharging
                      : BatteryMedium
                  "
                  class="size-5 text-muted-foreground"
                  aria-hidden="true"
                />
                <span class="tabular text-2xl font-semibold tracking-tight">{{
                  percent(data.hardware.battery.percent)
                }}</span>
              </p>
              <Meter
                :value="data.hardware.battery.percent"
                label="Battery charge"
                tone="var(--success)"
                :warn-at="101"
              />
              <p class="text-xs text-muted-foreground">
                {{
                  data.hardware.battery.charging
                    ? 'Charging'
                    : data.hardware.battery.pluggedIn
                      ? 'Plugged in'
                      : data.hardware.battery.minutes != null
                        ? `${duration(data.hardware.battery.minutes * 60)} left`
                        : 'On battery'
                }}
              </p>
            </template>
            <p v-else class="text-muted-foreground">
              This computer has no battery.
            </p>
          </template>

          <ul v-else-if="card === 'top'" class="-mx-2 flex flex-col">
            <li v-for="row in data.topCPU" :key="row.pid">
              <button
                type="button"
                class="flex w-full items-center gap-3 rounded-md px-2 py-1.5 text-left outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                @click="openProcess(row.pid)"
              >
                <span class="min-w-0 flex-1 truncate font-medium">{{
                  row.name
                }}</span>
                <span class="tabular w-16 text-right">{{
                  percent(row.cpu, 1)
                }}</span>
                <span class="tabular w-20 text-right text-muted-foreground">{{
                  bytes(row.memory)
                }}</span>
              </button>
            </li>
          </ul>

          <template v-else-if="card === 'health'">
            <Skeleton v-if="!health" class="h-12" />
            <ul v-else class="flex flex-col gap-2.5">
              <li
                v-for="disk in health.disks"
                :key="disk.name"
                class="flex items-start gap-2"
              >
                <HeartPulse
                  class="mt-0.5 size-4 text-muted-foreground"
                  aria-hidden="true"
                />
                <span class="min-w-0 flex-1"
                  ><span class="block truncate">{{ disk.name }}</span
                  ><span class="text-xs text-muted-foreground"
                    >{{ disk.kind }} {{ bytes(disk.size) }}</span
                  ></span
                >
                <span
                  class="font-medium"
                  :class="healthTone[disk.health as keyof typeof healthTone]"
                  >{{ capital(disk.health) }}</span
                >
              </li>
            </ul>
            <StatusNote :status="health?.diskStatus" compact />
          </template>

          <template v-else-if="card === 'containers'">
            <Skeleton v-if="!health" class="h-12" />
            <ul
              v-else-if="health.containers.length"
              class="flex flex-col gap-1"
            >
              <li
                v-for="item in health.containers.slice(0, 8)"
                :key="item.id"
                class="flex items-center gap-3 py-1"
              >
                <span class="min-w-0 flex-1 truncate"
                  ><span class="font-medium">{{ item.name }}</span>
                  <span class="text-muted-foreground">{{
                    item.image
                  }}</span></span
                >
                <span class="tabular text-muted-foreground">{{
                  item.cpu || missing
                }}</span>
                <span
                  class="tabular w-28 truncate text-right text-muted-foreground"
                  >{{ item.memory.split(' / ')[0] || missing }}</span
                >
                <Badge
                  :variant="item.state === 'running' ? 'secondary' : 'outline'"
                  >{{ capital(item.state) }}</Badge
                >
              </li>
            </ul>
            <p
              v-else-if="health.containerStatus.state === 'available'"
              class="text-muted-foreground"
            >
              No containers yet.
            </p>
            <StatusNote :status="health?.containerStatus" compact />
          </template>
        </CardContent>
      </Card>
    </div>
  </div>
</template>
