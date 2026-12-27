<script setup lang="ts">
import { computed, ref } from 'vue'
import { BellRing, CircleCheck, CircleDashed } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { Alert } from '@/lib/api'
import { fail } from '@/lib/ui'

const props = defineProps<{
  alerts?: Alert[]
  /** What to expect on this screen, such as a desktop notification. */
  notice: string
  start: () => Promise<Alert>
  acknowledge: (id: number) => Promise<void>
}>()
const id = ref<number>()
const first = ref<Alert>()
const alert = computed(
  () => props.alerts?.find((a) => a.id === id.value) ?? first.value,
)
async function run() {
  try {
    first.value = await props.start()
    id.value = first.value.id
  } catch (error) {
    fail(error)
  }
}
const steps = computed(() => {
  const state = alert.value?.state
  return [
    ['The alert opened', true],
    [props.notice, true],
    [
      'You acknowledged it',
      state === 'acknowledged' || !!alert.value?.acknowledged,
    ],
    ['It resolved by itself', state === 'resolved'],
  ] as [string, boolean][]
})
const done = computed(() => alert.value?.state === 'resolved')
</script>

<template>
  <Button variant="outline" size="sm" @click="run"
    ><BellRing aria-hidden="true" />Send a test alert</Button
  >
  <Dialog :open="!!id" @update:open="(on: boolean) => !on && (id = undefined)">
    <DialogContent class="max-w-md">
      <DialogHeader
        ><DialogTitle>{{
          done ? 'The test is finished' : 'Test alert sent'
        }}</DialogTitle
        ><DialogDescription
          >Nothing is wrong with a machine. This checks that alerts reach
          you.</DialogDescription
        ></DialogHeader
      >
      <ol class="flex flex-col gap-3" aria-live="polite">
        <li
          v-for="[text, ok] in steps"
          :key="text"
          class="flex items-center gap-2.5"
          :class="!ok && 'text-muted-foreground'"
        >
          <component
            :is="ok ? CircleCheck : CircleDashed"
            class="size-4 shrink-0"
            :class="ok && 'text-success'"
            :aria-label="ok ? 'Done' : 'Waiting'"
          />{{ text }}
        </li>
      </ol>
      <DialogFooter>
        <Button
          v-if="alert?.state === 'open'"
          @click="acknowledge(alert.id).catch(fail)"
          >Acknowledge the test</Button
        >
        <template v-else-if="done"
          ><Button variant="outline" @click="run">Run again</Button
          ><Button @click="id = undefined">Done</Button></template
        >
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
