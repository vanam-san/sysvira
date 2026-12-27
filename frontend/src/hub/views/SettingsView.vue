<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import { useClipboard } from '@vueuse/core'
import { toast } from 'vue-sonner'
import { UserPlus } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import PageHeader from '@/components/PageHeader.vue'
import { fail } from '@/lib/ui'
import { hub, type HubSettings, type Person, type Role } from '../api'
import { session } from '../store'

const form = ref<HubSettings>()
const people = shallowRef<Person[]>([])
const fingerprint = ref('')
const me = ref(0)
async function load() {
  try {
    const now = await hub.settings()
    form.value ??= { ...now.settings }
    people.value = now.people
    fingerprint.value = now.fingerprint
    me.value = now.me
  } catch (error) {
    fail(error)
  }
}
void load()
const busy = ref(false)
async function save() {
  busy.value = true
  try {
    form.value = await hub.saveSettings(form.value!)
    if (session.value)
      session.value = { ...session.value, address: form.value.address }
    toast.success('Saved')
  } catch (error) {
    fail(error)
  } finally {
    busy.value = false
  }
}
const lists = {
  detailDays: {
    label: 'Keep detailed readings for',
    options: [7, 14, 30, 90],
    unit: 'days',
  },
  longDays: {
    label: 'Keep hourly readings for',
    options: [90, 180, 365, 730, 1825],
    unit: 'days',
  },
  askHours: {
    label: 'Forget waiting requests after',
    options: [1, 24, 72, 168],
    unit: 'hours',
  },
} as const
const options = (key: keyof typeof lists) =>
  [...new Set([...lists[key].options, form.value![key]])].sort((a, b) => a - b)

const roles: Record<string, { title: string; text: string }> = {
  see: { title: 'See', text: 'Machines, graphs and alerts' },
  acknowledge: {
    title: 'See and acknowledge',
    text: 'Also acknowledge alerts',
  },
  everything: {
    title: 'Everything',
    text: 'Also keys, agents, rules and people',
  },
}
const adding = ref(false)
const name = ref('')
const role = ref<Role>('see')
const made = ref('')
const { copy, copied } = useClipboard({ legacy: true })
function open() {
  name.value = ''
  role.value = 'see'
  made.value = ''
  adding.value = true
}
async function add() {
  try {
    made.value = (await hub.addPerson(name.value, role.value)).link
    await load()
  } catch (error) {
    fail(error)
  }
}
async function newLink(person: Person) {
  try {
    made.value = (await hub.personLink(person.id)).link
    adding.value = true
  } catch (error) {
    fail(error)
  }
}
const leaving = ref<Person>()
async function remove() {
  const person = leaving.value!
  leaving.value = undefined
  try {
    await hub.removePerson(person.id)
  } catch (error) {
    fail(error)
  }
  await load()
}
</script>

<template>
  <div class="flex flex-col gap-4">
    <PageHeader
      title="Settings"
      description="This hub and the people who use it"
    />
    <slot />
    <form v-if="form" class="contents" @submit.prevent="save">
      <Card>
        <CardHeader
          ><CardTitle><h2>Hub</h2></CardTitle></CardHeader
        >
        <CardContent class="flex flex-col gap-5">
          <div class="flex flex-col gap-2">
            <Label for="address">Address</Label
            ><Input
              id="address"
              v-model="form.address"
              required
              class="max-w-sm"
              aria-describedby="address-hint"
            />
            <p id="address-hint" class="text-xs text-muted-foreground">
              Host and port that agents and browsers use, such as
              hub.example.lan:8443. New keys contain it. Agents that are already
              connected keep the address from their key.
            </p>
          </div>
          <div class="flex flex-wrap gap-x-8 gap-y-4">
            <div
              v-for="(item, key) in lists"
              :key="key"
              class="flex flex-col gap-2"
            >
              <Label :for="key">{{ item.label }}</Label>
              <Select
                :model-value="String(form[key])"
                @update:model-value="(v) => (form![key] = Number(v))"
              >
                <SelectTrigger :id="key" class="w-52"
                  ><SelectValue
                /></SelectTrigger>
                <SelectContent
                  ><SelectItem
                    v-for="n in options(key)"
                    :key="n"
                    :value="String(n)"
                    >{{ n }}
                    {{
                      n === 1 ? item.unit.slice(0, -1) : item.unit
                    }}</SelectItem
                  ></SelectContent
                >
              </Select>
            </div>
          </div>
          <div>
            <p class="text-sm font-medium">Certificate fingerprint</p>
            <p class="mt-1 font-mono text-xs break-all text-muted-foreground">
              {{ fingerprint }}
            </p>
            <p class="mt-1 text-xs text-muted-foreground">
              This hub made its own certificate, so browsers warn the first
              time. Compare this with the fingerprint that the browser shows for
              “Sysvira hub”.
            </p>
          </div>
          <Button type="submit" class="self-start max-sm:h-11" :disabled="busy"
            >Save</Button
          >
        </CardContent>
      </Card>
    </form>
    <Card>
      <CardHeader class="flex items-center gap-3"
        ><CardTitle class="mr-auto"><h2>People</h2></CardTitle
        ><Button variant="outline" size="sm" class="max-sm:h-11" @click="open"
          ><UserPlus aria-hidden="true" />Add a person</Button
        ></CardHeader
      >
      <CardContent>
        <ul>
          <li
            v-for="p in people"
            :key="p.id"
            class="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-border/50 py-3 last:border-0"
          >
            <div class="min-w-40 flex-1">
              <p class="font-medium break-words">
                {{ p.name }}<template v-if="p.id === me"> (you)</template>
              </p>
              <p class="text-[0.8125rem] text-muted-foreground">
                {{ roles[p.role]?.title
                }}<template v-if="!p.ready">
                  · hasn’t chosen a password</template
                >
              </p>
            </div>
            <Button
              variant="ghost"
              size="sm"
              class="max-sm:h-11"
              :aria-label="`New password link for ${p.name}`"
              @click="newLink(p)"
              >New password link</Button
            >
            <Button
              v-if="p.id !== me"
              variant="outline"
              size="sm"
              class="max-sm:h-11"
              :aria-label="`Remove ${p.name}`"
              @click="leaving = p"
              >Remove</Button
            >
          </li>
        </ul>
      </CardContent>
    </Card>
    <Dialog v-model:open="adding">
      <DialogContent class="max-w-md">
        <template v-if="made">
          <DialogHeader
            ><DialogTitle>Send this link</DialogTitle
            ><DialogDescription
              >It works once and for 48 hours. Whoever opens it chooses the
              password.</DialogDescription
            ></DialogHeader
          >
          <div class="flex gap-2">
            <Input
              :model-value="made"
              readonly
              aria-label="Link"
              class="font-mono text-xs"
              @focus="($event.target as HTMLInputElement).select()"
            /><Button variant="outline" @click="copy(made)">{{
              copied ? 'Copied' : 'Copy'
            }}</Button>
          </div>
          <DialogFooter
            ><Button class="max-sm:h-11" @click="adding = false"
              >Done</Button
            ></DialogFooter
          >
        </template>
        <form v-else class="contents" @submit.prevent="add">
          <DialogHeader
            ><DialogTitle>Add a person</DialogTitle
            ><DialogDescription
              >They get a one-time link to choose their own
              password.</DialogDescription
            ></DialogHeader
          >
          <div class="flex flex-col gap-2">
            <Label for="person">Name</Label
            ><Input id="person" v-model="name" required maxlength="60" />
          </div>
          <div class="flex flex-col gap-2">
            <Label for="role">What they can do</Label>
            <Select v-model="role">
              <SelectTrigger id="role" class="w-full"
                ><SelectValue
              /></SelectTrigger>
              <SelectContent
                ><SelectItem v-for="(r, id) in roles" :key="id" :value="id">{{
                  r.title
                }}</SelectItem></SelectContent
              >
            </Select>
            <p class="text-xs text-muted-foreground">{{ roles[role]?.text }}</p>
          </div>
          <DialogFooter class="max-sm:*:h-11"
            ><Button type="button" variant="outline" @click="adding = false"
              >Cancel</Button
            ><Button type="submit">Create link</Button></DialogFooter
          >
        </form>
      </DialogContent>
    </Dialog>
    <Dialog
      :open="!!leaving"
      @update:open="(on: boolean) => !on && (leaving = undefined)"
    >
      <DialogContent v-if="leaving" class="max-w-md">
        <DialogHeader
          ><DialogTitle>Remove {{ leaving.name }}?</DialogTitle
          ><DialogDescription
            >They’re signed out at once and can’t sign in
            again.</DialogDescription
          ></DialogHeader
        >
        <DialogFooter class="max-sm:*:h-11"
          ><Button variant="outline" @click="leaving = undefined">Cancel</Button
          ><Button variant="destructive" @click="remove"
            >Remove</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>
  </div>
</template>
