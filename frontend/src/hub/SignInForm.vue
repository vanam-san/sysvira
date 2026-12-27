<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ShieldCheck } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { capital } from '@/lib/format'
import { hub } from './api'
import { session, welcome } from './store'

const emit = defineEmits<{ done: [] }>()
const name = ref('')
const password = ref('')
const problem = ref('')
const busy = ref(false)
const invited = ref('')

onMounted(async () => {
  if (!welcome.value) return
  try {
    invited.value = (await hub.welcome(welcome.value)).name
  } catch (error) {
    problem.value = capital((error as Error).message)
    welcome.value = ''
  }
})
async function send() {
  busy.value = true
  problem.value = ''
  try {
    if (welcome.value) {
      await hub.welcome(welcome.value, password.value)
      welcome.value = ''
    } else await hub.login(name.value, password.value)
    emit('done')
  } catch (error) {
    problem.value = capital((error as Error).message) + '.'
  } finally {
    password.value = ''
    busy.value = false
  }
}
</script>

<template>
  <form class="flex flex-col gap-4" @submit.prevent="send">
    <div class="flex flex-col items-center gap-2 pb-2 text-center">
      <div
        class="grid size-10 place-items-center rounded-lg bg-primary text-primary-foreground"
      >
        <ShieldCheck class="size-5" aria-hidden="true" />
      </div>
      <h1 class="text-lg font-semibold tracking-tight">
        {{ welcome ? `Welcome, ${invited || '…'}` : 'Sign in to your hub' }}
      </h1>
      <p class="text-[0.8125rem] text-muted-foreground">
        {{ welcome ? 'Choose a password' : session?.address }}
      </p>
    </div>
    <div v-if="!welcome" class="flex flex-col gap-2">
      <Label for="name">Name</Label
      ><Input
        id="name"
        v-model="name"
        autocomplete="username"
        autocapitalize="none"
        required
        autofocus
        class="max-sm:h-11"
      />
    </div>
    <div class="flex flex-col gap-2">
      <Label for="password">Password</Label
      ><Input
        id="password"
        v-model="password"
        type="password"
        :autocomplete="welcome ? 'new-password' : 'current-password'"
        :minlength="welcome ? 12 : undefined"
        :aria-describedby="welcome ? 'hint' : undefined"
        required
        class="max-sm:h-11"
      />
      <p v-if="welcome" id="hint" class="text-xs text-muted-foreground">
        At least 12 characters.
      </p>
    </div>
    <p v-if="problem" class="text-destructive" role="alert">
      {{ problem }}
    </p>
    <Button type="submit" :disabled="busy" class="max-sm:h-11">{{
      welcome ? 'Save and sign in' : 'Sign in'
    }}</Button>
    <slot />
  </form>
</template>
