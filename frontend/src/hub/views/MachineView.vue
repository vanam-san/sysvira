<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, OctagonAlert, TriangleAlert } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { shortDate } from '@/lib/format'
import { ApiError, hub, type MachineDetail } from '../api'
import EventList from '../EventList.vue'
import { facts, shares } from '../format'
import MachineConnections from '../MachineConnections.vue'
import MachineContainers from '../MachineContainers.vue'
import MachineOverview from '../MachineOverview.vue'
import MachineProcesses from '../MachineProcesses.vue'
import MachineServices from '../MachineServices.vue'
import OnlineMark from '../OnlineMark.vue'
import { go, link, machines, route } from '../store'

const tabs = {
  overview: { title: 'Overview', view: MachineOverview },
  processes: { title: 'Processes', view: MachineProcesses },
  network: { title: 'Network', view: MachineConnections },
  containers: { title: 'Containers', view: MachineContainers },
  services: { title: 'Services and startup', view: MachineServices },
  events: { title: 'Events', view: undefined },
}
type Tab = keyof typeof tabs
const id = computed(() => route.value[1])
const tab = computed<Tab>(() =>
  route.value[2] in tabs ? (route.value[2] as Tab) : 'overview',
)
const range = ref('1h')
const data = shallowRef<MachineDetail>()
const gone = ref(false)

let timer = 0
let turn = 0
async function load() {
  clearTimeout(timer)
  const mine = ++turn
  try {
    const now = await hub.machine(id.value, range.value, '')
    if (mine !== turn) return
    data.value = now
    gone.value = false
  } catch (error) {
    if (mine !== turn) return
    gone.value = error instanceof ApiError && error.status === 404
  }
  // Long ranges move slowly and cost more to read.
  timer = window.setTimeout(load, range.value === '1h' ? 5000 : 30_000)
}
watch([id, range], load, { immediate: true })
onScopeDispose(() => {
  turn++
  clearTimeout(timer)
})
const machine = computed(() => data.value?.machine)
const alert = computed(
  () =>
    data.value?.alerts.find((a) => a.state === 'open') ?? data.value?.alerts[0],
)
</script>

<template>
  <div
    class="flex min-h-full flex-col gap-4"
    :class="tab !== 'overview' && 'h-full'"
  >
    <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
      <Button variant="ghost" size="sm" as-child class="-ml-2 max-sm:h-11"
        ><a :href="link('machines')"
          ><ArrowLeft aria-hidden="true" />All machines</a
        ></Button
      >
      <Select
        :model-value="id"
        @update:model-value="(v) => go('machine', String(v), tab)"
      >
        <SelectTrigger class="w-44 bg-card" aria-label="Machine"
          ><SelectValue
        /></SelectTrigger>
        <SelectContent
          ><SelectItem v-for="m in machines" :key="m.id" :value="m.id">{{
            m.name
          }}</SelectItem></SelectContent
        >
      </Select>
    </div>
    <p v-if="gone" class="py-12 text-center text-muted-foreground">
      This machine isn’t on the hub any more.
    </p>
    <template v-else-if="machine && data">
      <div>
        <h1
          class="flex flex-wrap items-center gap-3 text-lg font-semibold tracking-tight"
        >
          {{ machine.name }}<OnlineMark :online="machine.online" />
        </h1>
        <p class="text-[0.8125rem] text-muted-foreground">
          {{ facts(machine)
          }}<template v-if="machine.address"> · {{ machine.address }}</template>
          · Sysvira {{ machine.app }} · Shares:
          {{ shares(machine.shares).toLowerCase() }}
        </p>
      </div>
      <Tabs
        :model-value="tab"
        @update:model-value="(v) => go('machine', id, String(v))"
      >
        <div class="overflow-x-auto pb-1">
          <TabsList aria-label="Machine details">
            <TabsTrigger
              v-for="(item, name) in tabs"
              :key="name"
              :value="name"
              >{{ item.title }}</TabsTrigger
            >
          </TabsList>
        </div>
      </Tabs>
      <div
        v-if="alert && tab === 'overview'"
        class="flex flex-wrap items-center gap-x-3 gap-y-2 rounded-xl bg-card p-3 ring-1 ring-foreground/10"
      >
        <component
          :is="alert.severity === 'critical' ? OctagonAlert : TriangleAlert"
          class="size-4 shrink-0"
          :class="
            alert.severity === 'critical' ? 'text-destructive' : 'text-warning'
          "
          aria-hidden="true"
        />
        <p class="min-w-40 flex-1">
          <span class="font-medium">{{ alert.title }}</span>
          <span class="text-muted-foreground">
            · {{ alert.detail }} · since {{ shortDate(alert.started)
            }}<template v-if="data.alerts.length > 1">
              · {{ data.alerts.length - 1 }} more</template
            ></span
          >
        </p>
        <Button
          variant="outline"
          size="sm"
          class="max-sm:h-11"
          @click="go('alerts')"
          >Open alerts</Button
        >
      </div>
      <EventList v-if="tab === 'events'" :key="id" :machine="id" />
      <component
        :is="tabs[tab].view"
        v-else
        :key="id + tab"
        v-model:range="range"
        :data="data"
      />
    </template>
    <p v-else class="py-12 text-center text-muted-foreground" role="status">
      Loading…
    </p>
  </div>
</template>
