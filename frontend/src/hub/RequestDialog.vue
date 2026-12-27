<script setup lang="ts">
import { computed, ref } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { shortDate } from '@/lib/format'
import { fail } from '@/lib/ui'
import { hub } from './api'
import { code, shares } from './format'
import { refresh, requests } from './store'

/** Requests that this person put off stay in the list of agents. */
const later = ref(new Set<string>())
const request = computed(() =>
  requests.value.find((r) => !later.value.has(r.id + r.asked)),
)
const facts = computed(() =>
  request.value
    ? [
        ['System', `${request.value.os}, ${request.value.arch}`],
        ['Address', request.value.address],
        ['Sysvira', request.value.app],
        ['Shares', shares(request.value.shares)],
        ['Asked', shortDate(request.value.asked)],
      ]
    : [],
)
const busy = ref(false)
async function answer(accept: boolean) {
  if (!request.value) return
  busy.value = true
  try {
    const { id, asked } = request.value
    await (accept ? hub.accept(id) : hub.reject(id))
    later.value = new Set(later.value).add(id + asked)
    await refresh()
  } catch (error) {
    fail(error)
  } finally {
    busy.value = false
  }
}
function putOff() {
  if (request.value)
    later.value = new Set(later.value).add(
      request.value.id + request.value.asked,
    )
}
</script>

<template>
  <Dialog :open="!!request" @update:open="(on: boolean) => !on && putOff()">
    <DialogContent v-if="request" class="max-w-md">
      <DialogHeader
        ><DialogTitle class="break-words"
          >{{ request.name }} wants to connect</DialogTitle
        ><DialogDescription
          >It used the key “{{ request.key }}”. It can’t send readings until you
          accept it.</DialogDescription
        ></DialogHeader
      >
      <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
        <template v-for="[name, value] in facts" :key="name"
          ><dt class="text-muted-foreground">{{ name }}</dt>
          <dd class="break-words">{{ value }}</dd></template
        >
      </dl>
      <div class="rounded-lg bg-muted p-4 text-center">
        <p class="tabular text-3xl font-semibold tracking-widest">
          {{ code(request.code) }}
        </p>
        <p class="mt-1 text-[0.8125rem] text-muted-foreground">
          The same code must show on {{ request.name }}. If it’s different,
          reject the request.
        </p>
      </div>
      <DialogFooter class="max-sm:*:h-11">
        <Button variant="ghost" class="sm:mr-auto" @click="putOff"
          >Decide later</Button
        >
        <Button variant="outline" :disabled="busy" @click="answer(false)"
          >Reject</Button
        >
        <Button :disabled="busy" @click="answer(true)">Accept</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
