<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import uPlot from 'uplot'
import { useElementSize } from '@vueuse/core'
import { dark } from '@/lib/ui'

/** One app's band. The first band is at the bottom. */
export interface Band {
  name: string
  color: string
  values: (number | null)[]
}

const props = withDefaults(
  defineProps<{
    times: number[]
    bands: Band[]
    format: (value: number | null) => string
    label: string
    height?: number
    max?: number
    /** Charts with the same group share one time line under the pointer. */
    group?: string
  }>(),
  { height: 170, max: undefined, group: undefined },
)

const host = ref<HTMLElement>()
const { width } = useElementSize(host)
const hover = ref<number | null>(null)
const inside = ref(false)
const left = ref(0)
let chart: uPlot | undefined

const steps = [0, 1, 2, 3, 4].flatMap((power) =>
  [1, 2, 5, 10, 20, 50, 100, 200, 500].map((n) => n * 1024 ** power),
)
const color = (name: string) =>
  getComputedStyle(document.documentElement).getPropertyValue(name).trim()

/** Each line is drawn at the sum of its band and the bands below it. */
const sums = computed(() => {
  const total: (number | null)[] = props.times.map(() => null)
  return props.bands.map((band) =>
    band.values.map((value, i) => {
      if (value != null) total[i] = (total[i] ?? 0) + value
      return total[i]
    }),
  )
})
const totals = computed(() => sums.value.at(-1) ?? [])
const data = () =>
  [props.times.map((t) => t / 1000), ...sums.value] as uPlot.AlignedData

const hour = new Intl.DateTimeFormat('en-GB', {
  hour: '2-digit',
  minute: '2-digit',
})
const day = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })
const full = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
})
const long = () =>
  (props.times.at(-1) ?? 0) - (props.times[0] ?? 0) > 36 * 3600_000

function build() {
  chart?.destroy()
  if (!host.value || !width.value) return
  const text = color('--muted-foreground')
  chart = new uPlot(
    {
      width: width.value,
      height: props.height,
      legend: { show: false },
      cursor: {
        y: false,
        drag: { x: false, y: false },
        points: { show: false },
        sync: props.group ? { key: props.group } : undefined,
      },
      padding: [8, 8, 0, 0],
      scales: {
        x: { time: true },
        y: {
          range: (_u, _min, max) => [
            0,
            props.max ?? Math.max((max ?? 0) * 1.12, 1),
          ],
        },
      },
      axes: [
        {
          stroke: text,
          grid: { show: false },
          ticks: { show: false },
          font: '11px sans-serif',
          size: 26,
          space: 60,
          incrs: [60, 300, 600, 900, 1800, 3600, 10800, 21600, 86400, 432000],
          values: (_u, s) =>
            s.map((v) => (long() ? day : hour).format(v * 1000)),
        },
        {
          stroke: text,
          grid: { stroke: color('--border'), width: 1 },
          ticks: { show: false },
          font: '11px sans-serif',
          size: 72,
          space: 34,
          incrs: props.max === 100 ? [25, 50] : steps,
          values: (_u, s) => s.map((v) => props.format(v)),
        },
      ],
      series: [
        {},
        ...props.bands.map((band, index) => ({
          label: band.name,
          stroke: color(band.color),
          width: 1.75,
          // Bands fill the space between two lines. The lowest fills to zero.
          fill: index ? undefined : color(band.color) + '52',
          points: { show: false },
          spanGaps: false,
        })),
      ],
      bands: props.bands.slice(1).map((band, index) => ({
        series: [index + 2, index + 1] as [number, number],
        fill: color(band.color) + '52',
      })),
      hooks: {
        setCursor: [
          (u) => {
            hover.value = u.cursor.idx ?? null
            left.value = u.cursor.left ?? 0
          },
        ],
      },
    },
    data(),
    host.value,
  )
}

onMounted(build)
onBeforeUnmount(() => chart?.destroy())
watch(
  [
    dark,
    () => props.bands.map((b) => b.name + b.color).join(),
    () => props.max,
  ],
  () => nextTick(build),
)
watch(width, (now) =>
  chart ? chart.setSize({ width: now, height: props.height }) : build(),
)
watch(
  () => [props.times, props.bands],
  () => chart?.setData(data()),
)

const at = computed(() =>
  inside.value && hover.value != null && totals.value[hover.value] != null
    ? hover.value
    : null,
)
const latest = computed(() => totals.value.at(-1) ?? null)
</script>

<template>
  <figure
    class="relative min-w-0"
    @mouseenter="inside = true"
    @mouseleave="inside = false"
  >
    <div
      ref="host"
      class="w-full"
      role="img"
      :aria-label="`${label}. Now ${format(latest)}. ${bands
        .slice()
        .reverse()
        .map((b) => `${b.name} ${format(b.values.at(-1) ?? null)}`)
        .join(', ')}`"
      :style="{ height: `${height}px` }"
    />
    <div
      v-if="at != null"
      class="tabular pointer-events-none absolute top-2 z-10 w-52 rounded-lg border bg-popover p-2.5 text-xs shadow-md"
      :style="
        left + 72 > width / 2
          ? { right: `${width - left - 60}px` }
          : { left: `${left + 84}px` }
      "
      aria-hidden="true"
    >
      <p class="mb-1.5 flex justify-between text-muted-foreground">
        <span>{{ full.format(times[at]) }}</span><span
          class="font-medium text-foreground"
          >{{ format(totals[at]) }}</span
        >
      </p>
      <p
        v-for="band in bands.slice().reverse()"
        :key="band.name"
        class="flex items-center gap-2 leading-5"
      >
        <span
          class="size-2 shrink-0 rounded-[2px]"
          :style="{ background: `var(${band.color})` }"
        /><span class="truncate">{{ band.name }}</span
        ><span class="ml-auto">{{ format(band.values[at]) }}</span>
      </p>
    </div>
  </figure>
</template>
