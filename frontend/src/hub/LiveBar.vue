<script setup lang="ts">
import { Pause, Play } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import SearchBox from '@/components/SearchBox.vue'
import StatusNote from '@/components/StatusNote.vue'
import type { Status } from '@/lib/api'
import { time } from '@/lib/format'

defineProps<{ what: string; at: number; status?: Status; note?: Status }>()
const query = defineModel<string>('query', { required: true })
const paused = defineModel<boolean>('paused', { required: true })
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center gap-3">
      <SearchBox
        v-model="query"
        :label="`Filter ${what}`"
        :placeholder="`Search ${what}`"
      />
      <slot />
      <span
        v-if="at"
        class="tabular ml-auto text-[0.8125rem] text-muted-foreground"
        >{{ paused ? 'Paused at' : 'Updated' }} {{ time(at) }}</span
      >
      <Button variant="outline" size="sm" @click="paused = !paused"
        ><Play v-if="paused" aria-hidden="true" /><Pause
          v-else
          aria-hidden="true"
        />{{ paused ? 'Resume' : 'Pause' }}</Button
      >
    </div>
    <StatusNote :status="status ?? note" />
  </div>
</template>
