<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import uPlot from 'uplot'
import { useElementSize } from '@vueuse/core'
import { time } from '@/lib/format'
import { dark } from '@/lib/store'

export interface Line {
  label: string
  color: string
  values: (number | null)[]
}

const props = withDefaults(
  defineProps<{
    times: number[]
    lines: Line[]
    format: (value: number | null) => string
    label: string
    height?: number
    max?: number
    axes?: boolean
    legend?: boolean
  }>(),
  { legend: true, height: 150, max: undefined },
)

const host = ref<HTMLElement>()
const { width } = useElementSize(host)
const hover = ref<number | null>(null)
let chart: uPlot | undefined

// Round steps for percentages and for sizes in powers of 1024.
const steps = [0, 1, 2, 3, 4].flatMap((power) =>
  [1, 2, 5, 10, 20, 50, 100, 200, 500].map((n) => n * 1024 ** power),
)

const color = (name: string) =>
  getComputedStyle(document.documentElement).getPropertyValue(name).trim()
const data = () =>
  [
    props.times.map((t) => t / 1000),
    ...props.lines.map((l) => l.values),
  ] as uPlot.AlignedData

function build() {
  chart?.destroy()
  if (!host.value || !width.value) return
  const text = color('--muted-foreground')
  const grid = { stroke: color('--border'), width: 1 }
  chart = new uPlot(
    {
      width: width.value,
      height: props.height,
      legend: { show: false },
      cursor: { y: false, drag: { x: false, y: false }, points: { size: 7 } },
      padding: props.axes ? [8, 8, 0, 0] : [4, 0, 2, 0],
      scales: {
        x: { time: true },
        y: {
          range: (_u, _min, max) => [
            0,
            props.max ?? Math.max((max ?? 0) * 1.15, 1),
          ],
        },
      },
      axes: props.axes
        ? [
            {
              stroke: text,
              grid: { show: false },
              ticks: { show: false },
              font: '11px sans-serif',
              size: 26,
              space: 70,
              incrs: [1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900],
              values: (u, s) =>
                s.map((v) =>
                  time(v * 1000).slice(
                    0,
                    (u.scales.x.max ?? 0) - (u.scales.x.min ?? 0) < 120 ? 8 : 5,
                  ),
                ),
            },
            {
              stroke: text,
              grid,
              ticks: { show: false },
              font: '11px sans-serif',
              size: 68,
              space: 34,
              incrs: props.max ? [25, 50] : steps,
              values: (_u, s) => s.map((v) => props.format(v)),
            },
          ]
        : [{ show: false }, { show: false }],
      series: [
        {},
        ...props.lines.map((line, index) => ({
          label: line.label,
          stroke: color(line.color),
          width: 1.75,
          // A dashed second line stays distinct without colour.
          dash: index ? [5, 3] : undefined,
          fill: index ? undefined : color(line.color) + '1f',
          points: { show: false },
          spanGaps: false,
        })),
      ],
      hooks: { setCursor: [(u) => (hover.value = u.cursor.idx ?? null)] },
    },
    data(),
    host.value,
  )
}

onMounted(build)
onBeforeUnmount(() => chart?.destroy())
watch([dark, () => props.lines.length, () => props.max], () => nextTick(build))
watch(width, (now) =>
  chart ? chart.setSize({ width: now, height: props.height }) : build(),
)
watch(
  () => props.times,
  () => chart?.setData(data()),
)

const latest = (line: Line) =>
  line.values[hover.value ?? line.values.length - 1] ?? null
</script>

<template>
  <figure class="min-w-0" @mouseleave="hover = null">
    <figcaption
      v-if="legend"
      class="flex min-h-5 flex-wrap items-center gap-x-4 text-xs text-muted-foreground"
    >
      <span
        v-for="(line, index) in lines"
        :key="line.label"
        class="flex items-center gap-1.5"
      >
        <svg width="14" height="4" aria-hidden="true">
          <line
            x1="0"
            y1="2"
            x2="14"
            y2="2"
            :stroke="`var(${line.color})`"
            stroke-width="2.5"
            :stroke-dasharray="index ? '4 2' : undefined"
          />
        </svg>
        {{ line.label }}
        <span class="tabular font-medium text-foreground">{{
          format(latest(line))
        }}</span>
      </span>
      <span v-if="hover != null && times[hover]" class="tabular ml-auto">{{
        time(times[hover])
      }}</span>
    </figcaption>
    <div
      ref="host"
      class="mt-1 w-full"
      role="img"
      :aria-label="`${label}. ${lines.map((l) => `${l.label} ${format(l.values.at(-1) ?? null)}`).join(', ')}`"
      :style="{ height: `${height}px` }"
    />
  </figure>
</template>
