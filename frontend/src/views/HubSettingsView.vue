<script setup lang="ts">
import { ref } from 'vue'
import { ExternalLink } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import PageHeader from '@/components/PageHeader.vue'
import { can, session } from '@/hub/store'
import SettingsView from '@/hub/views/SettingsView.vue'
import { forgetHub, link, openInBrowser } from '@/lib/hub'
import { save, settings } from '@/lib/store'

const switches = [
  ['hubRequests', 'Agents that want to connect'],
  ['hubAlerts', 'New and resolved alerts'],
  ['hubFirst', 'Open the hub when Sysvira starts'],
] as const
const leaving = ref(false)
</script>

<template>
  <component
    :is="can('everything') ? SettingsView : 'div'"
    class="flex flex-col gap-4"
  >
    <PageHeader
      v-if="!can('everything')"
      title="Settings"
      description="This app and your hub"
    />
    <div class="grid gap-4 xl:grid-cols-2">
      <Card>
        <CardHeader
          ><CardTitle><h2>This app’s connection</h2></CardTitle></CardHeader
        >
        <CardContent class="flex flex-col gap-4">
          <dl class="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2">
            <dt class="text-muted-foreground">Hub</dt>
            <dd class="break-all">{{ link?.address }}</dd>
            <dt class="text-muted-foreground">Version</dt>
            <dd>{{ session?.version }}</dd>
            <dt class="text-muted-foreground">Signed in as</dt>
            <dd class="break-words">{{ session?.name }}</dd>
            <dt class="text-muted-foreground">Fingerprint</dt>
            <dd class="font-mono text-xs break-all">{{ link?.fingerprint }}</dd>
          </dl>
          <div class="flex flex-wrap gap-2">
            <Button variant="outline" size="sm" @click="openInBrowser"
              ><ExternalLink aria-hidden="true" />Open in browser</Button
            >
            <Button variant="outline" size="sm" @click="leaving = true"
              >Forget this hub</Button
            >
          </div>
        </CardContent>
      </Card>
      <Card v-if="settings">
        <CardHeader
          ><CardTitle><h2>Notifications from the hub</h2></CardTitle
          ><CardDescription
            >They also appear while Sysvira is in the tray, as long as you’re
            signed in.</CardDescription
          ></CardHeader
        >
        <CardContent class="flex flex-col gap-4">
          <div
            v-for="[key, text] in switches"
            :key="key"
            class="flex items-center justify-between gap-4"
            :class="key === 'hubFirst' && 'border-t pt-4'"
          >
            <Label :for="key" class="font-normal">{{ text }}</Label>
            <Switch
              :id="key"
              :model-value="settings[key]"
              @update:model-value="(on) => save({ [key]: on })"
            />
          </div>
        </CardContent>
      </Card>
    </div>
    <Dialog v-model:open="leaving">
      <DialogContent class="max-w-md">
        <DialogHeader
          ><DialogTitle>Forget this hub?</DialogTitle
          ><DialogDescription
            >This app signs out and no longer shows the hub. The hub and its
            machines stay as they are.</DialogDescription
          ></DialogHeader
        >
        <DialogFooter
          ><Button variant="outline" @click="leaving = false">Cancel</Button
          ><Button
            variant="destructive"
            @click="((leaving = false), forgetHub())"
            >Forget</Button
          ></DialogFooter
        >
      </DialogContent>
    </Dialog>
  </component>
</template>
