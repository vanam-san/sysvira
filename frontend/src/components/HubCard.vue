<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { api, type HubConnection } from '@/lib/api'
import { capital, dateTime, duration } from '@/lib/format'
import { fail, poll } from '@/lib/ui'

const hub = shallowRef<HubConnection>()
poll(
  async () => {
    hub.value = await api.hub()
  },
  () => 3000,
)

const states: Record<string, string> = {
  waiting: 'Waiting for the hub to accept this computer',
  connected: 'Connected',
  retrying: 'The hub can’t be reached',
  rejected: 'The hub rejected this computer',
  removed: 'The hub removed this computer',
  expired: 'The request expired. Run setup again.',
}
const ago = (at: number) =>
  `${duration(Math.max(0, Math.round((Date.now() - at) / 1000)))} ago`
const facts = computed(() => {
  const s = hub.value?.status
  if (!s) return []
  const list: [string, string][] = [
    [
      'Status',
      hub.value?.running || ['rejected', 'removed', 'expired'].includes(s.state)
        ? (states[s.state] ?? s.state)
        : 'The agent service isn’t running',
    ],
    ['Hub', s.hub],
  ]
  if (s.state === 'waiting')
    list.push(['Code', `${s.code.slice(0, 3)} ${s.code.slice(3)}`])
  if (s.accepted) list.push(['Accepted', dateTime(s.accepted)])
  if (s.lastSent) list.push(['Last sent', ago(s.lastSent)])
  if (s.queued || s.events)
    list.push([
      'Waiting to send',
      `${s.queued} readings, ${s.events} events. Kept for 1 hour.`,
    ])
  if (s.reason) list.push(['Reason', capital(s.reason)])
  return list
})
type Name = keyof HubConnection['status']['shares']
const names: [Name, string][] = [
  ['events', 'Events'],
  ['services', 'Services and startup'],
  ['apps', 'App names and what each app uses'],
  ['connections', 'Network connections'],
  ['containers', 'Containers'],
]
const busy = ref(false)
const leaving = ref(false)
async function act(work: () => Promise<unknown>) {
  busy.value = true
  try {
    await work()
    hub.value = await api.hub()
  } catch (error) {
    fail(error)
  } finally {
    busy.value = false
  }
}
const share = (name: Name, on: boolean) =>
  act(() => api.shareWithHub({ ...hub.value!.status.shares, [name]: on }))
</script>

<template>
  <Card v-if="hub">
    <CardHeader
      ><CardTitle><h2>Hub connection</h2></CardTitle
      ><CardDescription v-if="!hub.setUp"
        >This computer isn’t connected to a hub, so nothing is sent
        anywhere.</CardDescription
      ></CardHeader
    >
    <CardContent v-if="!hub.setUp" class="text-[0.8125rem]">
      To send readings to your own hub, create a key there and run
      <code>sysvira setup</code> here as an administrator.
    </CardContent>
    <CardContent v-else-if="hub.problem" class="text-destructive">{{
      capital(hub.problem)
    }}</CardContent>
    <CardContent v-else class="flex flex-col gap-4">
      <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
        <template v-for="[name, value] in facts" :key="name"
          ><dt class="text-muted-foreground">{{ name }}</dt>
          <dd class="tabular break-words">{{ value }}</dd></template
        >
      </dl>
      <fieldset class="flex flex-col gap-3" :disabled="busy">
        <legend class="mb-3 font-medium">Shared besides readings</legend>
        <div
          v-for="[name, text] in names"
          :key="name"
          class="flex items-center justify-between gap-4"
        >
          <Label :for="`share-${name}`" class="font-normal">{{ text }}</Label>
          <Switch
            :id="`share-${name}`"
            :model-value="hub.status.shares[name]"
            :disabled="busy"
            @update:model-value="(on) => share(name, on)"
          />
        </div>
      </fieldset>
      <p class="text-xs text-muted-foreground">
        Command lines and file names are never sent. Only an administrator of
        this computer can change this, so the system asks for one. The hub can’t
        change anything here.
      </p>
      <Button
        variant="outline"
        size="sm"
        class="self-start"
        :disabled="busy"
        @click="leaving = true"
        >Disconnect</Button
      >
    </CardContent>
    <Dialog v-model:open="leaving">
      <DialogContent class="max-w-md">
        <DialogHeader
          ><DialogTitle>Disconnect from the hub?</DialogTitle
          ><DialogDescription
            >This computer stops sending readings. The hub keeps its history. To
            connect again you need a new key.</DialogDescription
          ></DialogHeader
        >
        <DialogFooter
          ><Button variant="outline" @click="leaving = false">Cancel</Button
          ><Button
            variant="destructive"
            @click="((leaving = false), act(api.leaveHub))"
            >Disconnect</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>
  </Card>
</template>
