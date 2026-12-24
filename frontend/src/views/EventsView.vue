<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import {
  Download,
  Info,
  Pause,
  Play,
  Settings2,
  Timer,
  Trash2,
  TriangleAlert,
  OctagonAlert,
} from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import EmptyState from '@/components/EmptyState.vue'
import PageHeader from '@/components/PageHeader.vue'
import SearchBox from '@/components/SearchBox.vue'
import Segmented from '@/components/Segmented.vue'
import StatusNote from '@/components/StatusNote.vue'
import { api, type Timeline, type TimelineEvent } from '@/lib/api'
import { capital, time } from '@/lib/format'
import { fail, go, openProcess, poll } from '@/lib/store'

const data = shallowRef<Timeline>()
const paused = ref(false)
const query = ref('')
const severity = ref<'all' | 'warning' | 'critical'>('all')
const category = ref('all')
const limit = ref(200)
const clearing = ref(false)
poll(
  async () => {
    if (!paused.value || !data.value) data.value = await api.timeline()
  },
  () => 1500,
)

const categories = computed(() =>
  [...new Set(data.value?.events.map((e) => e.category))].sort(),
)
const matches = computed(() => {
  const text = query.value.trim().toLowerCase()
  return (data.value?.events ?? []).filter(
    (e) =>
      (severity.value === 'all' ||
        e.severity === severity.value ||
        (severity.value === 'warning' && e.severity === 'critical')) &&
      (category.value === 'all' || e.category === category.value) &&
      (!text ||
        `${e.title} ${e.detail} ${e.source} ${e.target}`
          .toLowerCase()
          .includes(text)),
  )
})
const days = computed(() => {
  const groups: { day: string; events: TimelineEvent[] }[] = []
  const format = new Intl.DateTimeFormat('en-GB', {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
  })
  const today = new Date().toDateString()
  for (const event of [...matches.value]
    .sort((a, b) => b.time - a.time)
    .slice(0, limit.value)) {
    const day =
      new Date(event.time).toDateString() === today
        ? 'Today'
        : format.format(event.time)
    if (groups.at(-1)?.day !== day) groups.push({ day, events: [] })
    groups.at(-1)!.events.push(event)
  }
  return groups
})
const icons = { info: Info, warning: TriangleAlert, critical: OctagonAlert }
const tones = {
  info: 'text-muted-foreground',
  warning: 'text-warning',
  critical: 'text-destructive',
}
const limited = computed(
  () => data.value?.sources.filter((s) => s.status.state !== 'available') ?? [],
)

async function save() {
  try {
    const name = await api.export('events')
    if (name) toast.success(`Saved ${name}`)
  } catch (error) {
    fail(error)
  }
}
async function clear() {
  clearing.value = false
  await api.clearEvents()
  data.value = await api.timeline()
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Events"
      :description="`What changed on this computer${paused ? '. Paused' : ''}`"
    >
      <Button variant="outline" size="sm" @click="paused = !paused"
        ><component :is="paused ? Play : Pause" aria-hidden="true" />{{
          paused ? 'Resume' : 'Pause'
        }}</Button
      >
      <Button variant="outline" size="sm" @click="save"
        ><Download aria-hidden="true" />Export</Button
      >
      <Button variant="outline" size="sm" @click="clearing = true"
        ><Trash2 aria-hidden="true" />Clear</Button
      >
      <Button variant="outline" size="sm" @click="go('settings')"
        ><Settings2 aria-hidden="true" />Rules</Button
      >
    </PageHeader>
    <div class="flex flex-wrap items-center gap-3">
      <SearchBox
        v-model="query"
        label="Filter events"
        placeholder="Search events"
      />
      <Segmented
        v-model="severity"
        label="Severity"
        :options="[
          { value: 'all', label: 'All' },
          { value: 'warning', label: 'Warnings' },
          { value: 'critical', label: 'Critical' },
        ]"
      />
      <Select v-model="category">
        <SelectTrigger class="w-44 bg-card" aria-label="Category"
          ><SelectValue
        /></SelectTrigger>
        <SelectContent
          ><SelectItem value="all">All categories</SelectItem
          ><SelectItem v-for="name in categories" :key="name" :value="name">{{
            name
          }}</SelectItem></SelectContent
        >
      </Select>
      <span class="tabular ml-auto text-xs text-muted-foreground"
        >{{ matches.length }} events</span
      >
    </div>
    <StatusNote
      v-for="source in limited"
      :key="source.name"
      :status="{
        state: source.status.state,
        detail: `${capital(source.name)}: ${source.status.detail}`,
      }"
    />
    <div
      class="min-h-0 flex-1 overflow-auto rounded-xl bg-card px-4 ring-1 ring-foreground/10 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      tabindex="0"
      role="region"
      aria-label="Timeline"
    >
      <section v-for="group in days" :key="group.day">
        <h2
          class="sticky top-0 bg-card pt-4 pb-1 text-xs font-medium text-muted-foreground"
        >
          {{ group.day }}
        </h2>
        <ol>
          <li
            v-for="event in group.events"
            :key="event.id"
            class="flex items-start gap-3 border-b border-border/50 py-2.5"
          >
            <time
              class="tabular mt-px w-16 shrink-0 text-xs leading-5 text-muted-foreground"
              :datetime="new Date(event.time).toISOString()"
              >{{ time(event.time) }}</time
            >
            <component
              :is="icons[event.severity as keyof typeof icons]"
              class="mt-0.5 size-4 shrink-0"
              :class="tones[event.severity as keyof typeof tones]"
              :aria-label="capital(event.severity)"
            />
            <div class="min-w-0 flex-1">
              <p class="font-medium break-words">{{ event.title }}</p>
              <p
                v-if="event.detail"
                class="text-[0.8125rem] break-words text-muted-foreground"
              >
                {{ event.detail }}
              </p>
            </div>
            <span class="shrink-0 text-xs leading-5 text-muted-foreground"
              >{{ event.category
              }}<template v-if="event.source !== 'Sysvira'">
                · {{ event.source }}</template
              ></span
            >
            <Button
              v-if="event.pid"
              variant="ghost"
              size="xs"
              :aria-label="`PID ${event.pid}, open process`"
              @click="openProcess(event.pid)"
              >PID {{ event.pid }}</Button
            >
          </li>
        </ol>
      </section>
      <Button
        v-if="matches.length > limit"
        variant="ghost"
        class="my-3 w-full"
        @click="limit += 200"
        >Show older events</Button
      >
      <EmptyState
        v-if="data && !matches.length"
        :icon="Timer"
        title="No events to show"
        text="Changes appear here while Sysvira runs."
      />
    </div>
    <Dialog v-model:open="clearing">
      <DialogContent class="max-w-sm">
        <DialogHeader
          ><DialogTitle>Clear the timeline?</DialogTitle
          ><DialogDescription
            >This removes Sysvira’s recorded events. Your system’s own logs
            aren’t touched.</DialogDescription
          ></DialogHeader
        >
        <DialogFooter
          ><Button variant="outline" @click="clearing = false"
            >Keep events</Button
          ><Button variant="destructive" @click="clear"
            >Clear timeline</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>
  </div>
</template>
