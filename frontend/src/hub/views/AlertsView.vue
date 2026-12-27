<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { BellOff, Settings2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AlertList from '@/components/AlertList.vue'
import AlertTest from '@/components/AlertTest.vue'
import PageHeader from '@/components/PageHeader.vue'
import StackChart from '@/components/StackChart.vue'
import type { Alert } from '@/lib/api'
import { percent } from '@/lib/format'
import { fail } from '@/lib/ui'
import { hub, inApp } from '../api'
import {
  alerts,
  allowNotifications,
  can,
  canNotify,
  go,
  machineName,
  permission,
  refresh,
} from '../store'

async function acknowledge(id: number, note = '', again = 0) {
  try {
    await hub.acknowledge(id, note, again)
    await refresh()
  } catch (error) {
    fail(error)
  }
}
async function test() {
  const alert = await hub.test()
  await refresh()
  return alert
}
type Detail = Awaited<ReturnType<typeof hub.alert>>
const details = shallowRef<Record<number, Detail>>({})
const wanted = ref<number>()
function want(alert: Alert) {
  if (wanted.value !== alert.id) wanted.value = alert.id
  return details.value[alert.id]
}
watch(wanted, async (id) => {
  if (!id) return
  try {
    details.value = { [id]: await hub.alert(id) }
  } catch {
    // The steps and facts are already on screen without the graph.
  }
})
const notice = computed(() =>
  permission.value === 'granted'
    ? 'A desktop notification was sent to this browser'
    : 'Notifications are off in this browser',
)
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Alerts"
      description="What needs attention on every machine"
    >
      <Button
        v-if="!inApp && canNotify && permission === 'default'"
        variant="outline"
        size="sm"
        @click="allowNotifications"
        ><BellOff aria-hidden="true" />Turn on notifications</Button
      >
      <AlertTest
        v-if="can('everything')"
        :alerts="alerts"
        :notice="notice"
        :start="test"
        :acknowledge="(id) => acknowledge(id)"
      />
      <Button variant="outline" size="sm" @click="go('rules')"
        ><Settings2 aria-hidden="true" />Rules</Button
      >
    </PageHeader>
    <AlertList
      :alerts="alerts"
      :machine="machineName"
      :can-acknowledge="can('acknowledge')"
      :acknowledge="acknowledge"
    >
      <template #detail="{ alert }">
        <section v-if="(want(alert)?.points.length ?? 0) > 1">
          <h3 class="mb-2 text-xs font-medium text-muted-foreground">
            {{ alert.kind === 'high_mem' ? 'Memory' : 'CPU' }} around the alert
          </h3>
          <StackChart
            :times="want(alert)!.points.map((p) => p[0])"
            :bands="[
              {
                name: alert.kind === 'high_mem' ? 'Memory' : 'CPU',
                color: alert.kind === 'high_mem' ? '--chart-2' : '--chart-1',
                values: want(alert)!.points.map((p) => p[1]),
              },
            ]"
            :format="percent"
            :max="100"
            :height="130"
            :label="`Readings around ${alert.title}`"
          />
        </section>
        <Button
          v-if="alert.machine"
          variant="outline"
          class="max-sm:h-11"
          @click="go('machine', alert.machine)"
          >Open {{ machineName(alert.machine) }}</Button
        >
      </template>
    </AlertList>
  </div>
</template>
