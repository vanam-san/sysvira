<script setup lang="ts">
import { Settings2 } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import AlertList from '@/components/AlertList.vue'
import AlertTest from '@/components/AlertTest.vue'
import PageHeader from '@/components/PageHeader.vue'
import { api } from '@/lib/api'
import { alerts, fail, go, info } from '@/lib/store'

async function acknowledge(id: number, note = '', again = 0) {
  try {
    await api.acknowledge(id, note, again)
    alerts.value = await api.alerts()
  } catch (error) {
    fail(error)
  }
}
async function test() {
  const alert = await api.testAlert()
  alerts.value = await api.alerts()
  return alert
}
</script>

<template>
  <div class="flex h-full min-h-0 flex-col gap-4">
    <PageHeader
      title="Alerts"
      description="What needs attention on this computer"
    >
      <AlertTest
        :alerts="alerts"
        :notice="
          info?.notifications && !info.demo
            ? 'A desktop notification was sent'
            : 'Desktop notifications aren’t available here'
        "
        :start="test"
        :acknowledge="(id) => acknowledge(id)"
      />
      <Button variant="outline" size="sm" @click="go('settings')"
        ><Settings2 aria-hidden="true" />Rules</Button
      >
    </PageHeader>
    <AlertList :alerts="alerts" can-acknowledge :acknowledge="acknowledge" />
  </div>
</template>
