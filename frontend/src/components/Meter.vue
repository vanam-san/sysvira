<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{
  value: number | null
  label: string
  tone?: string
  warnAt?: number
}>()
const high = computed(
  () => props.value != null && props.value >= (props.warnAt ?? 90),
)
</script>

<template>
  <div
    role="meter"
    :aria-label="label"
    aria-valuemin="0"
    aria-valuemax="100"
    :aria-valuenow="Math.round(value ?? 0)"
    :aria-valuetext="value == null ? 'Unavailable' : `${Math.round(value)}%`"
    class="h-1.5 w-full overflow-hidden rounded-full bg-secondary"
  >
    <div
      class="h-full rounded-full transition-[width] duration-300"
      :style="{
        width: `${Math.min(100, value ?? 0)}%`,
        background: high ? 'var(--destructive)' : (tone ?? 'var(--primary)'),
      }"
    />
  </div>
</template>
