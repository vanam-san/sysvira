<script setup lang="ts">
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import Segmented from '@/components/Segmented.vue'
import { allowNotifications, canNotify, permission } from '../store'
import { theme } from '../theme'
import SettingsView from './SettingsView.vue'
</script>

<template>
  <SettingsView>
    <Card>
      <CardHeader
        ><CardTitle><h2>This browser</h2></CardTitle></CardHeader
      >
      <CardContent class="flex flex-col gap-5">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <p>Theme</p>
          <Segmented
            v-model="theme"
            label="Theme"
            :options="[
              { value: 'system', label: 'System' },
              { value: 'light', label: 'Light' },
              { value: 'dark', label: 'Dark' },
            ]"
          />
        </div>
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="min-w-48 flex-1">
            <p>Desktop notifications</p>
            <p class="text-xs text-muted-foreground">
              {{
                permission === 'granted'
                  ? 'On. They show while the hub is open in a tab.'
                  : canNotify && permission === 'default'
                    ? 'They show while the hub is open in a tab.'
                    : 'This browser blocks them for this address. Browsers often do that until you trust the hub’s certificate.'
              }}
            </p>
          </div>
          <Button
            v-if="canNotify && permission === 'default'"
            variant="outline"
            size="sm"
            @click="allowNotifications"
            >Turn on</Button
          >
        </div>
      </CardContent>
    </Card>
  </SettingsView>
</template>
