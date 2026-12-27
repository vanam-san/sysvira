<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  BellRing,
  Check,
  CircleCheck,
  Eye,
  OctagonAlert,
  TriangleAlert,
} from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Textarea } from '@/components/ui/textarea'
import EmptyState from '@/components/EmptyState.vue'
import SearchBox from '@/components/SearchBox.vue'
import Segmented from '@/components/Segmented.vue'
import type { Alert } from '@/lib/api'
import { capital, dateTime, duration, percent, shortDate } from '@/lib/format'

const props = defineProps<{
  alerts?: Alert[]
  /** Shown before each alert's detail when there is more than one machine. */
  machine?: (id: string) => string
  /** False for people who may only look. */
  canAcknowledge: boolean
  acknowledge: (id: number, note: string, again: number) => Promise<void>
}>()
defineSlots<{ detail?: (props: { alert: Alert }) => unknown }>()

type View = 'active' | 'open' | 'acknowledged' | 'resolved'
const view = ref<View>('active')
const query = ref('')
const limit = ref(100)
const count = (state: string) =>
  props.alerts?.filter((a) => a.state === state).length ?? 0
const views = computed(() => {
  const [open, seen] = [count('open'), count('acknowledged')]
  return [
    { value: 'active' as View, label: `Active ${open + seen}` },
    { value: 'open' as View, label: `Open ${open}` },
    { value: 'acknowledged' as View, label: `Acknowledged ${seen}` },
    { value: 'resolved' as View, label: `Resolved ${count('resolved')}` },
  ]
})
const where = (alert: Alert) => props.machine?.(alert.machine) ?? ''
const matches = computed(() => {
  const text = query.value.trim().toLowerCase()
  return (props.alerts ?? []).filter(
    (a) =>
      (view.value === 'active'
        ? a.state !== 'resolved'
        : a.state === view.value) &&
      (!text ||
        `${a.title} ${a.detail} ${a.target} ${where(a)}`
          .toLowerCase()
          .includes(text)),
  )
})

const states = {
  open: { label: 'Open', icon: BellRing, tone: '' },
  acknowledged: { label: 'Acknowledged', icon: Eye, tone: 'text-primary' },
  resolved: { label: 'Resolved', icon: CircleCheck, tone: 'text-success' },
}
const state = (a: Alert) => states[a.state as keyof typeof states]
const tone = (a: Alert) =>
  a.severity === 'critical' ? 'text-destructive' : 'text-warning'
const lasted = (a: Alert) =>
  duration(((a.resolved || Date.now()) - a.started) / 1000)

// Dialogs keep showing the live alert, so they follow its state.
const live = (id?: number) => props.alerts?.find((a) => a.id === id)
const asking = ref<number>()
const asked = computed(() => live(asking.value))
const note = ref('')
const again = ref('0')
const busy = ref(false)
function ask(alert: Alert) {
  note.value = ''
  again.value = '0'
  asking.value = alert.id
}
async function confirm() {
  if (!asked.value) return
  busy.value = true
  try {
    await props.acknowledge(asked.value.id, note.value, Number(again.value))
    asking.value = undefined
  } finally {
    busy.value = false
  }
}

const detail = ref<number>()
const shown = computed(() => live(detail.value))
const similar = computed(
  () =>
    props.alerts?.filter(
      (a) =>
        shown.value &&
        a.machine === shown.value.machine &&
        a.kind === shown.value.kind &&
        a.target === shown.value.target &&
        a.started > Date.now() - 7 * 86400_000,
    ).length ?? 0,
)
const facts = computed(() => {
  const a = shown.value
  if (!a) return []
  const rows: [string, string][] = [
    ['Started', dateTime(a.started)],
    ['Lasted', lasted(a)],
  ]
  if (a.peak != null)
    rows.push([
      a.kind === 'battery' ? 'Lowest' : 'Highest',
      `${percent(a.peak)}, ${shortDate(a.peakAt)}`,
    ])
  rows.push(['Times in 7 days', String(similar.value)])
  return rows
})
const words: Record<string, string> = {
  opened: 'Opened',
  worse: 'Became critical',
  acknowledged: 'Acknowledged',
  resolved: 'Resolved',
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col gap-4">
    <div class="flex flex-wrap items-center gap-3">
      <SearchBox
        v-model="query"
        label="Filter alerts"
        placeholder="Search alerts"
      />
      <Segmented
        v-model="view"
        label="State"
        :options="views"
        class="max-w-full flex-wrap"
      />
    </div>
    <div
      class="min-h-0 flex-1 overflow-auto rounded-xl bg-card px-4 ring-1 ring-foreground/10 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      tabindex="0"
      role="region"
      aria-label="Alerts"
    >
      <ul>
        <li
          v-for="alert in matches.slice(0, limit)"
          :key="alert.id"
          class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-border/50 py-3"
        >
          <component
            :is="alert.severity === 'critical' ? OctagonAlert : TriangleAlert"
            class="size-4 shrink-0"
            :class="tone(alert)"
            :aria-label="capital(alert.severity)"
          />
          <div class="min-w-48 flex-1">
            <p class="font-medium break-words">{{ alert.title }}</p>
            <p class="text-[0.8125rem] break-words text-muted-foreground">
              <template v-if="machine">{{ where(alert) }} · </template
              >{{ alert.detail }}
            </p>
          </div>
          <div class="w-44 text-[0.8125rem]">
            <p
              class="flex items-center gap-1.5 font-medium"
              :class="alert.state === 'open' ? tone(alert) : state(alert).tone"
            >
              <component
                :is="state(alert).icon"
                class="size-3.5"
                aria-hidden="true"
              />{{ state(alert).label }}
            </p>
            <p class="truncate text-muted-foreground">
              <template v-if="alert.state === 'acknowledged'"
                >{{ alert.by ? `${alert.by}, ` : ''
                }}{{ shortDate(alert.acknowledged)
                }}{{ alert.note ? `: ${alert.note}` : '' }}</template
              ><template v-else-if="alert.state === 'resolved'"
                >after {{ lasted(alert) }}</template
              ><template v-else>since {{ shortDate(alert.started) }}</template>
            </p>
          </div>
          <div class="flex w-full gap-2 sm:w-52 sm:justify-end">
            <Button
              v-if="alert.state === 'open' && canAcknowledge"
              size="sm"
              class="max-sm:h-11 max-sm:flex-1"
              :aria-label="`Acknowledge ${alert.title}`"
              @click="ask(alert)"
              >Acknowledge</Button
            >
            <Button
              variant="outline"
              size="sm"
              class="max-sm:h-11 max-sm:flex-1"
              :aria-label="`Details of ${alert.title}`"
              @click="detail = alert.id"
              >Details</Button
            >
          </div>
        </li>
      </ul>
      <Button
        v-if="matches.length > limit"
        variant="ghost"
        class="my-3 w-full"
        @click="limit += 100"
        >Show older alerts</Button
      >
      <EmptyState
        v-if="alerts && !matches.length"
        :icon="Check"
        :title="query ? 'No alerts match' : 'Nothing here'"
        :text="
          view === 'resolved'
            ? 'Alerts move here when the problem ends.'
            : 'Alerts open when a reading passes a limit in the rules.'
        "
      />
    </div>
    <p class="text-xs text-muted-foreground">
      Alerts resolve by themselves when the reading is back to normal.
      Acknowledging only stops reminders.
    </p>

    <Dialog
      :open="!!asked"
      @update:open="(on: boolean) => !on && (asking = undefined)"
    >
      <DialogContent v-if="asked" class="max-w-md">
        <DialogHeader
          ><DialogTitle>Acknowledge “{{ asked.title }}”</DialogTitle
          ><DialogDescription
            >This stops reminders. The alert stays active until the reading is
            back to normal, and opens again if it gets worse.</DialogDescription
          ></DialogHeader
        >
        <div class="flex flex-col gap-2">
          <Label for="note">Note, optional</Label
          ><Textarea id="note" v-model="note" maxlength="500" rows="2" />
          <p v-if="machine" class="text-xs text-muted-foreground">
            Everyone who signs in to the hub can read this.
          </p>
        </div>
        <div class="flex flex-col gap-2">
          <Label for="again">Remind me again</Label>
          <Select v-model="again">
            <SelectTrigger id="again" class="w-full"
              ><SelectValue
            /></SelectTrigger>
            <SelectContent
              ><SelectItem value="0">Don’t remind me</SelectItem
              ><SelectItem value="60">In 1 hour</SelectItem
              ><SelectItem value="240">In 4 hours</SelectItem
              ><SelectItem value="1440">Tomorrow</SelectItem></SelectContent
            >
          </Select>
        </div>
        <DialogFooter
          ><Button variant="outline" @click="asking = undefined">Cancel</Button
          ><Button :disabled="busy" @click="confirm"
            >Acknowledge</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>

    <Sheet
      :open="!!shown"
      @update:open="(on: boolean) => !on && (detail = undefined)"
    >
      <SheetContent v-if="shown" class="w-full overflow-auto sm:max-w-md">
        <SheetHeader
          ><SheetTitle>{{ shown.title }}</SheetTitle
          ><SheetDescription
            ><template v-if="machine">{{ where(shown) }} · </template
            >{{ capital(shown.severity) }} ·
            {{ state(shown).label.toLowerCase() }}</SheetDescription
          ></SheetHeader
        >
        <div class="flex flex-col gap-6 px-4 pb-6">
          <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
            <template v-for="[name, value] in facts" :key="name"
              ><dt class="text-muted-foreground">{{ name }}</dt>
              <dd class="tabular">{{ value }}</dd></template
            >
          </dl>
          <slot name="detail" :alert="shown" />
          <section>
            <h3 class="mb-2 text-xs font-medium text-muted-foreground">
              What happened
            </h3>
            <ol class="flex flex-col gap-3">
              <li
                v-for="(step, index) in shown.steps"
                :key="index"
                class="flex gap-3"
              >
                <time
                  class="tabular w-24 shrink-0 text-xs leading-5 text-muted-foreground"
                  :datetime="new Date(step.time).toISOString()"
                  >{{ shortDate(step.time) }}</time
                >
                <div class="min-w-0">
                  <p class="font-medium">
                    {{ words[step.what] ?? capital(step.what)
                    }}<template v-if="step.by"> by {{ step.by }}</template>
                  </p>
                  <p
                    v-if="step.note"
                    class="text-[0.8125rem] break-words text-muted-foreground"
                  >
                    {{ step.note }}
                  </p>
                </div>
              </li>
            </ol>
          </section>
        </div>
      </SheetContent>
    </Sheet>
  </div>
</template>
