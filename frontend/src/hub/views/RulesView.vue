<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { ArrowLeft, RotateCcw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import PageHeader from '@/components/PageHeader.vue'
import { fail } from '@/lib/ui'
import { hub, type Rule, type Rules } from '../api'
import { can, go, link, machineName, machines, route } from '../store'

const kinds: Record<
  string,
  { title: string; text: string; limits?: string; seconds?: number[] }
> = {
  high_cpu: {
    title: 'CPU use',
    text: 'Share of all cores',
    limits: 'above',
    seconds: [30, 60, 300, 600, 1800],
  },
  high_mem: {
    title: 'Memory use',
    text: 'Share of installed memory',
    limits: 'above',
    seconds: [30, 60, 300, 600, 1800],
  },
  disk: {
    title: 'Drive space used',
    text: 'Each drive by itself',
    limits: 'above',
  },
  battery: { title: 'Battery', text: 'Without a charger', limits: 'below' },
  offline: {
    title: 'Machine is offline',
    text: 'Always critical',
    seconds: [60, 120, 300, 900, 3600],
  },
  service: { title: 'Service failed', text: 'Always a warning' },
  health: { title: 'Drive health', text: 'What the drive reports itself' },
}
const machine = computed(() => route.value[1] ?? '')
const data = shallowRef<Rules>()
const saving = ref(false)
async function load() {
  try {
    data.value = await hub.rules(machine.value)
  } catch (error) {
    fail(error)
  }
}
watch(machine, load, { immediate: true })
const rule = (kind: string): Rule =>
  data.value!.own[kind] ?? data.value!.rules[kind]
async function change(kind: string, part: Partial<Rule>) {
  saving.value = true
  try {
    await hub.setRule(kind, { ...rule(kind), ...part }, machine.value)
  } catch (error) {
    fail(error)
  }
  await load()
  saving.value = false
}
async function reset(kind: string) {
  try {
    await hub.resetRule(kind, machine.value)
  } catch (error) {
    fail(error)
  }
  await load()
}
async function timing(part: {
  reminderMinutes?: number
  settleSeconds?: number
}) {
  try {
    await hub.saveSettings(part)
  } catch (error) {
    fail(error)
  }
  await load()
}
const span = (seconds: number) =>
  seconds < 60
    ? `${seconds} s`
    : seconds < 3600
      ? `${seconds / 60} min`
      : `${seconds / 3600} h`
const spans = (list: number[], now: number) =>
  [...new Set([...list, now])].sort((a, b) => a - b)
const locked = computed(() => !can('everything'))
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader
      title="Alert rules"
      :description="
        machine
          ? `Limits for ${machineName(machine)}. Anything you don’t change follows the rules for all machines.`
          : 'Used for every machine unless you change one machine'
      "
    >
      <Button variant="ghost" size="sm" as-child
        ><a :href="link('alerts')"
          ><ArrowLeft aria-hidden="true" />Back to alerts</a
        ></Button
      >
      <Select
        :model-value="machine || 'all'"
        @update:model-value="
          (v) => (v === 'all' ? go('rules') : go('rules', String(v)))
        "
      >
        <SelectTrigger class="w-48 bg-card" aria-label="Rules for"
          ><SelectValue
        /></SelectTrigger>
        <SelectContent
          ><SelectItem value="all">All machines</SelectItem
          ><SelectItem v-for="m in machines" :key="m.id" :value="m.id"
            >{{ m.name
            }}{{
              Object.keys(m.changed).length ? ', own limits' : ''
            }}</SelectItem
          ></SelectContent
        >
      </Select>
    </PageHeader>
    <p v-if="locked" class="text-muted-foreground">
      Only people who can do everything can change these.
    </p>
    <Card v-if="data" class="py-0">
      <CardContent class="px-4">
        <fieldset :disabled="saving || locked">
          <legend class="sr-only">Rules</legend>
          <div
            v-for="(kind, id) in kinds"
            :key="id"
            class="flex flex-wrap items-center gap-x-5 gap-y-3 border-b border-border/60 py-3.5 last:border-0"
            role="group"
            :aria-label="kind.title"
          >
            <div class="flex min-w-52 flex-1 items-center gap-3">
              <Switch
                :model-value="rule(id).enabled"
                :aria-label="`Watch: ${kind.title}`"
                :disabled="saving || locked"
                @update:model-value="(on) => change(id, { enabled: on })"
              />
              <div>
                <p class="font-medium">{{ kind.title }}</p>
                <p class="text-xs text-muted-foreground">
                  {{ kind.text
                  }}<template v-if="machine && data.own[id]">
                    · Changed for {{ machineName(machine) }}</template
                  >
                </p>
              </div>
            </div>
            <template v-if="kind.limits">
              <label
                v-for="[field, word] in [
                  ['threshold', 'Warning'],
                  ['critical', 'Critical'],
                ] as const"
                :key="field"
                class="flex items-center gap-2 text-[0.8125rem]"
                ><span class="text-muted-foreground"
                  >{{ word }} {{ kind.limits }}</span
                ><Input
                  type="number"
                  min="1"
                  max="100"
                  class="tabular h-8 w-16"
                  :model-value="rule(id)[field]"
                  :disabled="!rule(id).enabled || locked"
                  @change="
                    (e: Event) =>
                      change(id, {
                        [field]: Number((e.target as HTMLInputElement).value),
                      })
                  "
                /><span>%</span></label
              >
            </template>
            <Select
              v-if="kind.seconds"
              :model-value="String(rule(id).seconds)"
              :disabled="!rule(id).enabled || locked"
              @update:model-value="(v) => change(id, { seconds: Number(v) })"
            >
              <SelectTrigger
                class="w-32"
                size="sm"
                :aria-label="`${kind.title}: for at least`"
                ><SelectValue
              /></SelectTrigger>
              <SelectContent
                ><SelectItem
                  v-for="s in spans(kind.seconds, rule(id).seconds)"
                  :key="s"
                  :value="String(s)"
                  >for {{ span(s) }}</SelectItem
                ></SelectContent
              >
            </Select>
            <div class="flex items-center gap-2 text-[0.8125rem]">
              <Switch
                :id="`notify-${id}`"
                :model-value="rule(id).notify"
                :disabled="!rule(id).enabled || saving || locked"
                @update:model-value="(on) => change(id, { notify: on })"
              /><Label :for="`notify-${id}`" class="font-normal"
                >Notify<span class="sr-only">: {{ kind.title }}</span></Label
              >
            </div>
            <Button
              v-if="machine && data.own[id] && !locked"
              variant="ghost"
              size="sm"
              :aria-label="`Reset ${kind.title}`"
              @click="reset(id)"
              ><RotateCcw aria-hidden="true" />Reset</Button
            >
          </div>
        </fieldset>
      </CardContent>
    </Card>
    <Card v-if="data && !machine" class="gap-3">
      <CardHeader
        ><CardTitle><h2>Reminders</h2></CardTitle></CardHeader
      >
      <CardContent class="flex flex-wrap gap-x-8 gap-y-4">
        <div class="flex flex-col gap-2">
          <Label for="remind">Repeat open alerts every</Label>
          <Select
            :model-value="String(data.reminderMinutes)"
            :disabled="locked"
            @update:model-value="(v) => timing({ reminderMinutes: Number(v) })"
          >
            <SelectTrigger id="remind" class="w-44"
              ><SelectValue
            /></SelectTrigger>
            <SelectContent
              ><SelectItem value="0">Never</SelectItem
              ><SelectItem
                v-for="m in spans(
                  [30, 60, 240, 1440],
                  data.reminderMinutes || 60,
                )"
                :key="m"
                :value="String(m)"
                >{{ span(m * 60) }}</SelectItem
              ></SelectContent
            >
          </Select>
        </div>
        <div class="flex flex-col gap-2">
          <Label for="settle">Resolve after normal for</Label>
          <Select
            :model-value="String(data.settleSeconds)"
            :disabled="locked"
            @update:model-value="(v) => timing({ settleSeconds: Number(v) })"
          >
            <SelectTrigger id="settle" class="w-44"
              ><SelectValue
            /></SelectTrigger>
            <SelectContent
              ><SelectItem
                v-for="s in spans([30, 60, 300, 900], data.settleSeconds)"
                :key="s"
                :value="String(s)"
                >{{ span(s) }}</SelectItem
              ></SelectContent
            >
          </Select>
        </div>
      </CardContent>
    </Card>
  </div>
</template>
