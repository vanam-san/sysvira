<script setup lang="ts">
import { defineAsyncComponent, watchEffect } from 'vue'
import { useMediaQuery, usePreferredDark } from '@vueuse/core'
import { Download } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { releases, repository } from './links'
import still from '../../../docs/screenshots/overview-dark.png'
import tour from '../../../docs/screenshots/tour.webp'

// The interface is made for windows, so phones get a recording instead. They
// don't download the engine.
const wide = useMediaQuery('(min-width: 620px)')
const App = defineAsyncComponent(() => import('../App.vue'))

const dark = usePreferredDark()
watchEffect(() => {
  if (!wide.value) document.documentElement.classList.toggle('dark', dark.value)
})
</script>

<template>
  <App v-if="wide" />
  <main
    v-else
    class="flex min-h-dvh flex-col justify-center gap-5 bg-background p-5 text-foreground"
  >
    <h1 class="text-2xl font-semibold tracking-tight">Sysvira</h1>
    <p>
      See what your computer is doing. A read-only system monitor for Windows
      and Linux.
    </p>
    <picture>
      <source media="(prefers-reduced-motion: reduce)" :srcset="still" />
      <img
        :src="tour"
        width="1240"
        height="820"
        class="h-auto w-full rounded-lg ring-1 ring-foreground/10"
        alt="A tour of Sysvira with sample data: live charts, processes, a disk treemap, network connections and events"
      />
    </picture>
    <p class="text-muted-foreground">
      Open this page on a wider screen to try the live demo with sample data.
    </p>
    <div class="flex flex-wrap gap-2">
      <Button as="a" :href="releases"
        ><Download aria-hidden="true" />Download</Button
      >
      <Button as="a" variant="outline" :href="repository"
        >View on GitHub</Button
      >
    </div>
  </main>
</template>
