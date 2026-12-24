<script setup lang="ts">
import { computed } from 'vue'
import { CircleSlash, Clock, Info, LockKeyhole } from '@lucide/vue'
import type { Status } from '@/lib/api'

const props = defineProps<{ status?: Status; compact?: boolean }>()
const views = {
  partial: { icon: Info, label: 'Partly available' },
  unsupported: { icon: CircleSlash, label: 'Not supported here' },
  permission_required: { icon: LockKeyhole, label: 'Permission required' },
  temporarily_unavailable: { icon: Clock, label: 'Unavailable right now' },
}
const view = computed(() => views[props.status?.state as keyof typeof views])
</script>

<template>
  <div
    v-if="view"
    class="flex items-start gap-2 text-muted-foreground"
    :class="
      compact ? 'text-xs' : 'rounded-lg bg-muted px-3 py-2 text-[0.8125rem]'
    "
  >
    <component
      :is="view.icon"
      class="mt-0.5 size-4 shrink-0"
      aria-hidden="true"
    />
    <span
      ><span class="font-medium text-foreground">{{ view.label }}.</span>
      {{ status?.detail }}</span
    >
  </div>
</template>
