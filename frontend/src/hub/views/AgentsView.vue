<script setup lang="ts">
import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import { KeyRound, Plus, Radio } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import EmptyState from '@/components/EmptyState.vue'
import PageHeader from '@/components/PageHeader.vue'
import Segmented from '@/components/Segmented.vue'
import { shortDate } from '@/lib/format'
import { fail } from '@/lib/ui'
import { hub, type Agent, type Key } from '../api'
import { code, shares } from '../format'
import KeyDialog from '../KeyDialog.vue'
import OnlineMark from '../OnlineMark.vue'
import { refresh, requests } from '../store'

const agents = shallowRef<Agent[]>()
const keys = shallowRef<Key[]>([])
const view = ref<'accepted' | 'rejected' | 'removed'>('accepted')
const adding = ref(false)
async function load() {
  try {
    const now = await hub.agents()
    agents.value = now.agents
    keys.value = now.keys
  } catch (error) {
    if (!agents.value) fail(error)
  }
}
void load()
const timer = window.setInterval(load, 5000)
onScopeDispose(() => clearInterval(timer))
async function act(work: () => Promise<unknown>) {
  try {
    await work()
  } catch (error) {
    fail(error)
  }
  await Promise.all([load(), refresh()])
}
const by = (state: string) =>
  agents.value?.filter((a) => a.state === state) ?? []
const shown = computed(() => by(view.value))
const views = computed(() =>
  (['accepted', 'rejected', 'removed'] as const).map((value) => ({
    value,
    label: `${value[0].toUpperCase()}${value.slice(1)} ${by(value).length}`,
  })),
)
const leaving = ref<Agent>()
const history = ref(false)
function askRemove(agent: Agent) {
  history.value = false
  leaving.value = agent
}
async function remove() {
  const agent = leaving.value!
  leaving.value = undefined
  await act(() => hub.remove(agent.id, history.value))
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader title="Agents" description="Who can send readings to this hub">
      <Button size="sm" class="max-sm:h-11" @click="adding = true"
        ><Plus aria-hidden="true" />Create a key</Button
      >
    </PageHeader>
    <Card class="gap-2">
      <CardHeader
        ><CardTitle><h2>Waiting for you</h2></CardTitle></CardHeader
      >
      <CardContent>
        <p v-if="!requests.length" class="text-muted-foreground">
          Nobody is waiting.
        </p>
        <ul>
          <li
            v-for="r in requests"
            :key="r.id"
            class="flex flex-wrap items-center gap-x-6 gap-y-3 border-b border-border/50 py-3 last:border-0"
          >
            <div class="min-w-48 flex-1">
              <p class="font-medium break-words">{{ r.name }}</p>
              <p class="text-[0.8125rem] text-muted-foreground">
                {{ r.os }} · {{ r.address }} · key “{{ r.key }}” ·
                {{ shortDate(r.asked) }}
              </p>
            </div>
            <p>
              <span class="text-muted-foreground">Code </span
              ><span class="tabular text-lg font-semibold tracking-wider">{{
                code(r.code)
              }}</span>
            </p>
            <div class="flex gap-2 max-sm:w-full max-sm:*:h-11 max-sm:*:flex-1">
              <Button
                variant="outline"
                size="sm"
                :aria-label="`Reject ${r.name}`"
                @click="act(() => hub.reject(r.id))"
                >Reject</Button
              ><Button
                size="sm"
                :aria-label="`Accept ${r.name}`"
                @click="act(() => hub.accept(r.id))"
                >Accept</Button
              >
            </div>
          </li>
        </ul>
      </CardContent>
    </Card>
    <Card class="gap-2">
      <CardHeader class="flex flex-wrap items-center gap-3"
        ><CardTitle class="mr-auto"><h2>Machines</h2></CardTitle
        ><Segmented
          v-model="view"
          label="State"
          :options="views"
          class="max-w-full flex-wrap"
      /></CardHeader>
      <CardContent>
        <ul>
          <li
            v-for="a in shown"
            :key="a.id"
            class="flex flex-wrap items-center gap-x-6 gap-y-2 border-b border-border/50 py-3 last:border-0"
          >
            <div class="min-w-48 flex-1">
              <p class="flex flex-wrap items-center gap-x-3 font-medium">
                {{ a.name
                }}<OnlineMark v-if="view === 'accepted'" :online="a.online" />
              </p>
              <p class="text-[0.8125rem] text-muted-foreground">
                {{ a.os }} · {{ a.address }} · Sysvira {{ a.app
                }}<span v-if="a.newer" class="font-medium text-warning"
                  >, update ready</span
                >
              </p>
            </div>
            <p class="min-w-40 flex-1 text-[0.8125rem] text-muted-foreground">
              <template v-if="view === 'accepted'">{{
                shares(a.shares)
              }}</template><template v-else
                >{{ view === 'rejected' ? 'Rejected' : 'Removed' }}
                {{ shortDate(a.decided)
                }}<template v-if="view === 'rejected' && a.by">
                  by {{ a.by }}</template
                ></template
              >
            </p>
            <Button
              v-if="view === 'accepted'"
              variant="outline"
              size="sm"
              class="max-sm:h-11 max-sm:w-full"
              :aria-label="`Remove access for ${a.name}`"
              @click="askRemove(a)"
              >Remove access</Button
            >
            <Button
              v-else-if="view === 'rejected'"
              variant="outline"
              size="sm"
              class="max-sm:h-11 max-sm:w-full"
              :aria-label="`Unblock ${a.name}`"
              @click="act(() => hub.unblock(a.id))"
              >Unblock</Button
            >
            <Button
              v-else
              variant="outline"
              size="sm"
              class="max-sm:h-11 max-sm:w-full"
              :aria-label="`Delete history of ${a.name}`"
              @click="askRemove(a)"
              >Delete history</Button
            >
          </li>
        </ul>
        <EmptyState
          v-if="agents && !shown.length"
          :icon="Radio"
          title="Nobody here"
          :text="
            view === 'accepted'
              ? 'Machines appear here after you accept them.'
              : 'This list is empty.'
          "
        />
        <p
          v-if="view === 'rejected'"
          class="mt-2 text-xs text-muted-foreground"
        >
          A rejected machine can’t ask again. Unblock it to let it send a new
          request.
        </p>
        <p
          v-if="by('accepted').some((a) => a.newer) && view === 'accepted'"
          class="mt-2 text-xs text-muted-foreground"
        >
          The hub can’t change other machines. To update one, run the new
          installer or <code>sysvira setup</code> there.
        </p>
      </CardContent>
    </Card>
    <Card class="gap-2">
      <CardHeader
        ><CardTitle><h2>Keys</h2></CardTitle></CardHeader
      >
      <CardContent>
        <ul>
          <li
            v-for="k in keys"
            :key="k.id"
            class="flex flex-wrap items-center gap-x-6 gap-y-2 border-b border-border/50 py-3 last:border-0"
          >
            <KeyRound class="size-4 text-muted-foreground" aria-hidden="true" />
            <div class="min-w-40 flex-1">
              <p class="font-medium break-words">{{ k.name }}</p>
              <p class="font-mono text-xs text-muted-foreground">
                svk_…{{ k.hint }}
              </p>
            </div>
            <p class="min-w-48 flex-1 text-[0.8125rem] text-muted-foreground">
              {{ k.used }} of {{ k.uses }} used · until
              {{ shortDate(k.until) }} · by {{ k.by
              }}<span v-if="!k.ask" class="font-medium text-warning">
                · accepts without asking</span
              >
            </p>
            <Button
              variant="outline"
              size="sm"
              class="max-sm:h-11 max-sm:w-full"
              :aria-label="`Revoke ${k.name}`"
              @click="act(() => hub.revokeKey(k.id))"
              >Revoke</Button
            >
          </li>
        </ul>
        <p v-if="!keys.length" class="text-muted-foreground">
          No key works right now. Create one to add a machine.
        </p>
      </CardContent>
    </Card>
    <KeyDialog v-model="adding" @created="load" />
    <Dialog
      :open="!!leaving"
      @update:open="(on: boolean) => !on && (leaving = undefined)"
    >
      <DialogContent v-if="leaving" class="max-w-md">
        <template v-if="leaving.state === 'removed'">
          <DialogHeader
            ><DialogTitle>Delete the history of {{ leaving.name }}?</DialogTitle
            ><DialogDescription
              >Its readings, events and alerts are deleted from this hub. This
              can’t be undone.</DialogDescription
            ></DialogHeader
          >
        </template>
        <template v-else>
          <DialogHeader
            ><DialogTitle>Remove access for {{ leaving.name }}?</DialogTitle
            ><DialogDescription
              >It’s disconnected at once and its certificate stops working. To
              connect again it needs a new key and your
              approval.</DialogDescription
            ></DialogHeader
          >
          <div class="flex items-start gap-3">
            <Checkbox id="history" v-model="history" class="mt-0.5" />
            <div>
              <Label for="history">Also delete its history from this hub</Label>
              <p class="mt-1 text-xs text-muted-foreground">
                Readings, events and alerts. This can’t be undone.
              </p>
            </div>
          </div>
        </template>
        <DialogFooter class="max-sm:*:h-11"
          ><Button variant="outline" @click="leaving = undefined">Cancel</Button
          ><Button
            variant="destructive"
            @click="(leaving.state === 'removed' && (history = true), remove())"
            >{{
              leaving.state === 'removed' ? 'Delete history' : 'Remove access'
            }}</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>
  </div>
</template>
