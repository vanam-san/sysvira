<script setup lang="ts">
import { ref, watch } from 'vue'
import { useClipboard } from '@vueuse/core'
import { Check, Copy } from '@lucide/vue'
import { Button } from '@/components/ui/button'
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
import { Switch } from '@/components/ui/switch'
import { fail } from '@/lib/ui'
import { hub } from './api'

const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ created: [] }>()
const name = ref('')
const uses = ref('1')
const hours = ref('1')
const ask = ref(true)
const key = ref('')
const busy = ref(false)
const { copy, copied } = useClipboard({ legacy: true })
watch(open, () => {
  name.value = ''
  uses.value = '1'
  hours.value = '1'
  ask.value = true
  key.value = ''
})
async function create() {
  busy.value = true
  try {
    key.value = (
      await hub.createKey({
        name: name.value,
        uses: Number(uses.value),
        hours: Number(hours.value),
        ask: ask.value,
      })
    ).key
    emit('created')
  } catch (error) {
    fail(error)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-w-lg">
      <DialogHeader
        ><DialogTitle>Add agents with a key</DialogTitle
        ><DialogDescription>{{
          key
            ? 'Copy the key now. The hub keeps only a hash of it and can’t show it again.'
            : 'A key lets another computer ask to connect to this hub.'
        }}</DialogDescription></DialogHeader
      >
      <template v-if="key">
        <div class="flex flex-col gap-2">
          <Label for="key">Key</Label>
          <div class="flex gap-2">
            <Input
              id="key"
              :model-value="key"
              readonly
              class="font-mono text-xs"
              @focus="($event.target as HTMLInputElement).select()"
            /><Button variant="outline" @click="copy(key)"
              ><Check v-if="copied" aria-hidden="true" /><Copy
                v-else
                aria-hidden="true"
              />{{ copied ? 'Copied' : 'Copy' }}</Button
            >
          </div>
        </div>
        <div class="rounded-lg bg-muted p-3 text-[0.8125rem]">
          <p class="mb-2">Then on the other computer:</p>
          <p class="text-muted-foreground">Ubuntu or Fedora</p>
          <code class="mb-2 block font-mono">sudo sysvira setup --agent</code>
          <p class="text-muted-foreground">
            Windows: run the installer and choose Agent.
          </p>
        </div>
        <p class="text-xs text-muted-foreground">
          Setup asks for the key, so it stays out of the command history.
        </p>
        <DialogFooter
          ><Button class="max-sm:h-11" @click="open = false"
            >Done</Button
          ></DialogFooter
        >
      </template>
      <form v-else class="contents" @submit.prevent="create">
        <div class="flex flex-col gap-2">
          <Label for="key-name">Name</Label
          ><Input
            id="key-name"
            v-model="name"
            maxlength="60"
            placeholder="Lab machines"
            class="max-sm:h-11"
          />
        </div>
        <div class="grid grid-cols-2 gap-4">
          <div class="flex flex-col gap-2">
            <Label for="uses">Machines allowed</Label>
            <Select v-model="uses">
              <SelectTrigger id="uses" class="w-full"
                ><SelectValue
              /></SelectTrigger>
              <SelectContent
                ><SelectItem
                  v-for="n in ['1', '5', '10', '25', '100']"
                  :key="n"
                  :value="n"
                  >{{ n }}</SelectItem
                ></SelectContent
              >
            </Select>
          </div>
          <div class="flex flex-col gap-2">
            <Label for="hours">Expires after</Label>
            <Select v-model="hours">
              <SelectTrigger id="hours" class="w-full"
                ><SelectValue
              /></SelectTrigger>
              <SelectContent
                ><SelectItem value="1">1 hour</SelectItem
                ><SelectItem value="24">1 day</SelectItem
                ><SelectItem value="168">1 week</SelectItem
                ><SelectItem value="720">30 days</SelectItem></SelectContent
              >
            </Select>
          </div>
        </div>
        <div class="flex items-start justify-between gap-4">
          <div>
            <Label for="ask">Ask me before each agent connects</Label>
            <p class="mt-1 text-xs text-muted-foreground">
              Recommended. Turning this off accepts every machine that has the
              key.
            </p>
          </div>
          <Switch id="ask" v-model="ask" />
        </div>
        <DialogFooter class="max-sm:*:h-11"
          ><Button type="button" variant="outline" @click="open = false"
            >Cancel</Button
          ><Button type="submit" :disabled="busy"
            >Create a key</Button
          ></DialogFooter
        >
      </form>
    </DialogContent>
  </Dialog>
</template>
