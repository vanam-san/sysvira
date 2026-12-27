<script setup lang="ts">
import { computed } from 'vue'
import { Monitor, Server } from '@lucide/vue'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { openAlerts, requests } from '@/hub/store'
import { showHub } from '@/lib/hub'
import { go, page, side } from '@/lib/store'

/** What waits for a person on the hub, while the hub isn't shown. */
const waiting = computed(() =>
  side.value === 'hub' ? 0 : openAlerts.value + requests.value.length,
)
const show = (next: unknown) =>
  next === 'hub' ? showHub() : next === 'pc' && go(page.value)
</script>

<template>
  <ToggleGroup
    type="single"
    aria-label="Show"
    :model-value="side"
    :spacing="1"
    class="w-full gap-0.5 rounded-lg border p-0.5 group-data-[collapsible=icon]:flex-col"
    @update:model-value="show"
  >
    <ToggleGroupItem
      v-for="[value, label, icon] in [
        ['pc', 'This PC', Monitor],
        ['hub', 'Hub', Server],
      ] as const"
      :key="value"
      :value="value"
      :title="label"
      class="relative h-7 min-w-0 flex-1 gap-1.5 rounded-md px-2 text-[0.8125rem] text-muted-foreground group-data-[collapsible=icon]:size-7 group-data-[collapsible=icon]:flex-none group-data-[collapsible=icon]:px-0 data-[state=on]:bg-secondary data-[state=on]:font-medium data-[state=on]:text-foreground"
    >
      <component :is="icon" class="size-4" aria-hidden="true" />
      <span class="group-data-[collapsible=icon]:sr-only">{{ label }}</span>
      <span
        v-if="value === 'hub' && waiting"
        class="tabular min-w-4.5 rounded-full bg-warning px-1 text-center text-[0.6875rem] leading-4.5 font-semibold text-background group-data-[collapsible=icon]:absolute group-data-[collapsible=icon]:-top-1 group-data-[collapsible=icon]:-right-1"
        >{{ waiting > 99 ? '99+' : waiting
        }}<span class="sr-only"> need attention</span></span
      >
    </ToggleGroupItem>
  </ToggleGroup>
</template>
