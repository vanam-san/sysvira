<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { CircleAlert, CloudOff, RefreshCw } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import Fingerprint from '@/components/Fingerprint.vue'
import RequestDialog from '@/hub/RequestDialog.vue'
import SignInForm from '@/hub/SignInForm.vue'
import { can, refresh, route, session, state, trouble } from '@/hub/store'
import { api } from '@/lib/api'
import { shortDate } from '@/lib/format'
import { forgetHub, hubScreens, link, openInBrowser, versions } from '@/lib/hub'
import { go, info, page } from '@/lib/store'
import HubConnect from './HubConnect.vue'

const { current, parent, inside, check } = hubScreens
/** The identity that answers now, for a person who reinstalled the hub. */
const now = ref('')
watch(
  trouble,
  async (kind) => {
    now.value = ''
    if (kind !== 'identity' || !link.value) return
    now.value =
      (await api.lookAtHub(link.value.address).catch(() => undefined))
        ?.fingerprint ?? ''
  },
  { immediate: true },
)
const busy = ref(false)
async function again() {
  busy.value = true
  await (inside.value ? refresh() : check())
  busy.value = false
}
const step = computed(() => {
  if (!link.value) return 'loading'
  if (!link.value.address) return 'connect'
  if (trouble.value === 'identity') return 'changed'
  if (!session.value) return trouble.value ? 'silent' : 'loading'
  if (!inside.value) return 'signin'
  return versions.value === 'incompatible' ? 'version' : 'open'
})
</script>

<template>
  <template v-if="step === 'open'">
    <div
      v-if="trouble"
      role="status"
      class="mb-4 flex flex-wrap items-center gap-3 rounded-lg border border-destructive px-4 py-3"
    >
      <CloudOff class="size-5 text-destructive" aria-hidden="true" />
      <div class="min-w-60 flex-1">
        <p class="font-medium">The hub isn’t answering</p>
        <p class="text-[0.8125rem] text-muted-foreground">
          <template v-if="state"
            >These readings are from {{ shortDate(state.time) }}.
          </template>
          The app keeps trying. This PC is still monitored as usual.
        </p>
      </div>
      <Button variant="outline" size="sm" :disabled="busy" @click="again"
        ><RefreshCw aria-hidden="true" />Try now</Button
      >
    </div>
    <p
      v-else-if="versions !== 'same'"
      role="status"
      class="mb-4 rounded-lg bg-muted px-4 py-3 text-[0.8125rem]"
    >
      This hub runs Sysvira {{ session?.version }} and this app
      {{ info?.version }}. Update
      {{ versions === 'newer' ? 'this app' : 'the hub' }} so that every screen
      works.
    </p>
    <component :is="current" :key="parent + (route[1] ?? '')" />
    <RequestDialog v-if="can('everything')" />
  </template>
  <div v-else class="grid min-h-full place-items-center py-6">
    <p
      v-if="step === 'loading'"
      class="text-muted-foreground"
      role="status"
      aria-live="polite"
    >
      Loading…
    </p>
    <HubConnect v-else-if="step === 'connect'" />
    <div v-else-if="step === 'signin'" class="w-full max-w-sm">
      <SignInForm @done="check"
        ><p class="text-center text-xs text-muted-foreground">
          The app doesn’t store your password. You stay signed in until you quit
          Sysvira.
        </p></SignInForm
      >
    </div>
    <div v-else class="flex w-full max-w-md flex-col gap-4" role="alert">
      <div class="flex items-start gap-3">
        <div
          class="grid size-10 shrink-0 place-items-center rounded-lg bg-destructive/15 text-destructive"
        >
          <component
            :is="step === 'silent' ? CloudOff : CircleAlert"
            class="size-5"
            aria-hidden="true"
          />
        </div>
        <div>
          <h1 class="text-lg font-semibold tracking-tight">
            {{
              step === 'changed'
                ? 'This isn’t the hub you trusted'
                : step === 'version'
                  ? 'This hub and this app don’t fit together'
                  : 'The hub isn’t answering'
            }}
          </h1>
          <p class="text-[0.8125rem] text-muted-foreground">
            <template v-if="step === 'changed'"
              >Another computer may be using the hub’s address, or the hub was
              installed again. The app stopped before it sent
              anything.</template
            >
            <template v-else-if="step === 'version'"
              >The hub runs Sysvira {{ session?.version }} and this app
              {{ info?.version }}. Update the older one, or use the hub in a
              browser until then.</template
            >
            <template v-else
              >Nothing answers at {{ link?.address }}. Check that the hub’s
              computer is on. The app keeps trying.</template
            >
          </p>
        </div>
      </div>
      <template v-if="step === 'changed'">
        <template v-if="now">
          <p class="text-[0.8125rem] text-muted-foreground">Fingerprint now</p>
          <Fingerprint :value="now" class="-mt-2 text-destructive" />
        </template>
        <p class="text-[0.8125rem] text-muted-foreground">
          Forget this hub and connect again only if you or your administrator
          reinstalled it.
        </p>
      </template>
      <div class="flex flex-wrap justify-end gap-2">
        <Button variant="outline" @click="forgetHub">Forget this hub</Button>
        <Button v-if="step === 'changed'" @click="go(page)"
          >Stay disconnected</Button
        >
        <Button v-else-if="step === 'version'" @click="openInBrowser"
          >Open in browser</Button
        >
        <Button v-else :disabled="busy" @click="again">Try now</Button>
      </div>
    </div>
  </div>
</template>
