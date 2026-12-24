<script setup lang="ts">
import { computed } from 'vue'
import { Maximize2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import LineChart from '@/components/LineChart.vue'
import Meter from '@/components/Meter.vue'
import { percent, rate } from '@/lib/format'
import { overview, setCompact } from '@/lib/store'

const data = computed(() => overview.value)
const memory = computed(() =>
  data.value?.memory
    ? (100 * data.value.memory.used) / data.value.memory.total
    : null,
)
const gpu = computed(() => data.value?.hardware.gpus[0]?.percent ?? null)
</script>

<template>
  <main class="flex h-dvh flex-col gap-4 overflow-auto bg-background p-4">
    <div class="flex items-center justify-between">
      <h1 class="font-semibold">Sysvira</h1>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label="Back to the full window"
        @click="setCompact(false)"
        ><Maximize2 aria-hidden="true"
      /></Button>
    </div>
    <div
      v-for="[name, value, tone] in [
        ['CPU', data?.cpu ?? null, 'var(--chart-1)'],
        ['Memory', memory, 'var(--chart-2)'],
        ['Graphics', gpu, 'var(--chart-5)'],
      ] as [string, number | null, string][]"
      :key="name"
      class="flex flex-col gap-1.5"
    >
      <p class="flex items-baseline justify-between">
        <span class="text-muted-foreground">{{ name }}</span><span
          class="tabular text-lg font-semibold"
          >{{ percent(value) }}</span
        >
      </p>
      <Meter :value="value" :label="name" :tone="tone" />
    </div>
    <LineChart
      v-if="data"
      :times="data.series.times"
      :lines="[
        { label: 'Down', color: '--chart-3', values: data.series.down },
        { label: 'Up', color: '--chart-1', values: data.series.up },
      ]"
      :format="rate"
      :height="90"
      label="Network traffic"
    />
  </main>
</template>
