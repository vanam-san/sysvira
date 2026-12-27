<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { watchDebounced } from '@vueuse/core'
import { CalendarClock, CircleAlert, Info, OctagonAlert } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import EmptyState from '@/components/EmptyState.vue'
import SearchBox from '@/components/SearchBox.vue'
import Segmented from '@/components/Segmented.vue'
import { capital, shortDate } from '@/lib/format'
import { fail } from '@/lib/ui'
import { hub, type HubEvent } from './api'
import { link, machineName } from './store'

const props = defineProps<{ machine?: string }>()
const query = ref('')
const severity = ref<'all' | 'warning' | 'critical'>('all')
const list = shallowRef<HubEvent[]>()
const more = ref(false)
const ask = (before?: number) =>
  hub.events({
    machine: props.machine ?? '',
    severity: severity.value,
    q: query.value.trim(),
    ...(before ? { before: String(before) } : {}),
  })
let turn = 0
const older = ref(false)
async function load() {
  const mine = ++turn
  try {
    const now = await ask()
    if (mine !== turn) return
    list.value = now.events
    more.value = now.more
    older.value = false
  } catch (error) {
    if (!list.value) fail(error)
  }
}
async function next() {
  const last = list.value?.at(-1)
  if (!last) return
  older.value = true
  try {
    const now = await ask(last.time)
    list.value = [...list.value!, ...now.events]
    more.value = now.more
  } catch (error) {
    fail(error)
  }
}
void load()
watch(severity, load)
watchDebounced(query, load, { debounce: 250 })
// Someone who reads older events keeps their place.
const timer = window.setInterval(() => !older.value && load(), 10_000)
onScopeDispose(() => {
  turn++
  clearInterval(timer)
})
const looks = {
  critical: { icon: OctagonAlert, tone: 'text-destructive' },
  warning: { icon: CircleAlert, tone: 'text-warning' },
  info: { icon: Info, tone: 'text-muted-foreground' },
}
const lookOf = (e: HubEvent) =>
  looks[e.severity as keyof typeof looks] ?? looks.info
const empty = computed(() => list.value && !list.value.length)
</script>

<template>
  <div class="flex min-h-80 flex-1 flex-col gap-3">
    <div class="flex flex-wrap items-center gap-3">
      <SearchBox
        v-model="query"
        label="Filter events"
        placeholder="Search events"
      />
      <Segmented
        v-model="severity"
        label="Importance"
        :options="[
          { value: 'all', label: 'All' },
          { value: 'warning', label: 'Warnings' },
          { value: 'critical', label: 'Critical' },
        ]"
      />
    </div>
    <div
      class="min-h-0 flex-1 overflow-auto rounded-xl bg-card px-4 ring-1 ring-foreground/10 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      tabindex="0"
      role="region"
      aria-label="Events"
    >
      <ul>
        <li
          v-for="event in list"
          :key="event.row"
          class="flex items-start gap-3 border-b border-border/50 py-2.5"
        >
          <component
            :is="lookOf(event).icon"
            class="mt-0.5 size-4 shrink-0"
            :class="lookOf(event).tone"
            :aria-label="capital(event.severity)"
          />
          <div class="min-w-0 flex-1">
            <p class="font-medium break-words">{{ event.title }}</p>
            <p class="text-[0.8125rem] break-words text-muted-foreground">
              <template v-if="!machine"
                ><a
                  :href="link('machine', event.machine)"
                  class="text-foreground underline underline-offset-4"
                  >{{ machineName(event.machine) }}</a
                >
                · </template
              >{{ event.category
              }}<template v-if="event.detail"> · {{ event.detail }}</template>
            </p>
          </div>
          <time
            class="tabular shrink-0 text-xs leading-5 text-muted-foreground"
            :datetime="new Date(event.time).toISOString()"
            >{{ shortDate(event.time) }}</time
          >
        </li>
      </ul>
      <Button v-if="more" variant="ghost" class="my-3 w-full" @click="next"
        >Show older events</Button
      >
      <EmptyState
        v-if="empty"
        :icon="CalendarClock"
        title="No events"
        text="Nothing matches, or this machine doesn’t share its events."
      />
    </div>
  </div>
</template>
