<script setup lang="ts">
import { ref } from 'vue'
import { KeyRound, Server } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import Fingerprint from '@/components/Fingerprint.vue'
import { api } from '@/lib/api'
import { capital } from '@/lib/format'
import { link, trustHub } from '@/lib/hub'

const address = ref('')
const seen = ref<{ address: string; fingerprint: string }>()
const problem = ref('')
const busy = ref(false)
async function act(work: () => Promise<void>) {
  busy.value = true
  problem.value = ''
  try {
    await work()
  } catch (error) {
    problem.value = capital(
      error instanceof Error ? error.message : String(error),
    )
  } finally {
    busy.value = false
  }
}
const look = () =>
  act(async () => {
    seen.value = await api.lookAtHub(address.value)
  })
</script>

<template>
  <div v-if="seen" class="flex w-full max-w-md flex-col gap-4">
    <div class="flex items-start gap-3">
      <div
        class="grid size-10 shrink-0 place-items-center rounded-lg bg-accent text-accent-foreground"
      >
        <KeyRound class="size-5" aria-hidden="true" />
      </div>
      <div>
        <h1 class="text-lg font-semibold tracking-tight">Is this your hub?</h1>
        <p class="text-[0.8125rem] text-muted-foreground">
          Compare this fingerprint with the one on the hub, under Settings. They
          must be the same.
        </p>
      </div>
    </div>
    <dl class="flex gap-6">
      <dt class="text-muted-foreground">Address</dt>
      <dd class="break-all">{{ seen.address }}</dd>
    </dl>
    <Fingerprint :value="seen.fingerprint" />
    <p class="text-[0.8125rem] text-muted-foreground">
      You do this once. After that, the app checks it at every connection.
    </p>
    <p v-if="problem" class="text-destructive" role="alert">{{ problem }}</p>
    <div class="flex justify-end gap-2">
      <Button variant="outline" @click="seen = undefined">Cancel</Button>
      <Button
        :disabled="busy"
        @click="act(() => trustHub(seen!.address, seen!.fingerprint))"
        >They match</Button
      >
    </div>
  </div>
  <div v-else class="flex w-full max-w-lg flex-col gap-4">
    <div>
      <h1 class="text-lg font-semibold tracking-tight">Connect to a hub</h1>
      <p class="text-[0.8125rem] text-muted-foreground">
        A hub shows all your machines in one place. Nothing is contacted until
        you connect.
      </p>
    </div>
    <Card v-if="link?.found.connect">
      <CardContent class="flex flex-wrap items-center gap-3">
        <div
          class="grid size-10 shrink-0 place-items-center rounded-lg bg-accent text-accent-foreground"
        >
          <Server class="size-5" aria-hidden="true" />
        </div>
        <div class="min-w-40 flex-1">
          <p class="font-medium break-all">{{ link.found.address }}</p>
          <p class="text-[0.8125rem] text-muted-foreground">
            Found on this computer
          </p>
        </div>
        <Button
          :disabled="busy"
          @click="
            act(() => trustHub(link!.found.connect, link!.found.fingerprint))
          "
          >Connect</Button
        >
      </CardContent>
    </Card>
    <Card>
      <CardContent>
        <form class="flex flex-col gap-2" @submit.prevent="look">
          <h2 class="mb-2 font-medium">A hub on another computer</h2>
          <Label for="hub-address">Address</Label>
          <div class="flex gap-2">
            <Input
              id="hub-address"
              v-model="address"
              required
              placeholder="hub.example.lan:8443"
              autocapitalize="none"
              spellcheck="false"
              aria-describedby="hub-address-hint"
            /><Button
              type="submit"
              :variant="link?.found.connect ? 'outline' : 'default'"
              :disabled="busy"
              >Continue</Button
            >
          </div>
          <p
            id="hub-address-hint"
            class="text-[0.8125rem] text-muted-foreground"
          >
            The address and port that the hub shows under Settings.
          </p>
        </form>
      </CardContent>
    </Card>
    <p v-if="problem" class="text-destructive" role="alert">{{ problem }}</p>
    <p class="text-[0.8125rem] text-muted-foreground">
      No hub yet? Run the Sysvira installer on the computer that should be the
      hub and choose Hub. On Linux, run <code>sudo sysvira setup</code>.
    </p>
  </div>
</template>
