<script setup lang="ts">
import { computed } from 'vue'
import { ArrowDown, ArrowUp, FolderPlus, X } from '@lucide/vue'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Kbd } from '@/components/ui/kbd'
import { Label } from '@/components/ui/label'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import HubCard from '@/components/HubCard.vue'
import PageHeader from '@/components/PageHeader.vue'
import Segmented from '@/components/Segmented.vue'
import { api, type Rule } from '@/lib/api'
import { fail, info, save, settings } from '@/lib/store'

const cards: Record<string, string> = {
  cpu: 'CPU',
  memory: 'Memory',
  network: 'Network',
  disk: 'Disk activity',
  cores: 'CPU cores',
  volumes: 'Volumes',
  gpu: 'Graphics',
  sensors: 'Sensors',
  battery: 'Battery',
  top: 'Busiest processes',
  health: 'Disk health',
  containers: 'Containers',
}
const rules: [string, string, string?][] = [
  ['high_cpu', 'High CPU use', '%'],
  ['high_mem', 'High memory use', '%'],
  ['disk', 'Disk nearly full', '% used'],
  ['battery', 'Battery low', '% left'],
  ['folder', 'Watched folder grows', '% larger'],
  ['process', 'Processes start and exit'],
  ['network', 'Network connects or changes'],
  ['port', 'Ports open and close'],
  ['drive', 'Drives come and go'],
  ['service', 'Services change'],
  ['system', 'System log and memory'],
  ['device', 'USB devices'],
  ['power', 'Sleep, wake and charger'],
  ['session', 'Sign-in and screen lock'],
  ['app', 'Sysvira itself'],
]
const order = computed(() => {
  const shown = settings.value?.dashboard ?? []
  return [...shown, ...Object.keys(cards).filter((c) => !shown.includes(c))]
})
function toggleCard(card: string, on: boolean) {
  const shown = settings.value!.dashboard
  void save({
    dashboard: on ? [...shown, card] : shown.filter((c) => c !== card),
  })
}
function move(card: string, step: number) {
  const next = [...settings.value!.dashboard]
  const from = next.indexOf(card)
  next.splice(from, 1)
  next.splice(from + step, 0, card)
  void save({ dashboard: next })
}
function setRule(name: string, change: Partial<Rule>) {
  void save({
    rules: {
      ...settings.value!.rules,
      [name]: { ...settings.value!.rules[name], ...change },
    },
  })
}
function setNumber(
  name: string,
  field: 'threshold' | 'critical' | 'seconds',
  event: Event,
) {
  const input = event.target as HTMLInputElement
  if (input.checkValidity() && input.value)
    setRule(name, { [field]: Math.round(input.valueAsNumber) })
  else input.value = String(settings.value!.rules[name][field])
}
async function addFolder() {
  try {
    const path = await api.chooseFolder()
    if (path)
      await save({ watchFolders: [...settings.value!.watchFolders, path] })
  } catch (error) {
    fail(error)
  }
}
async function report(kind: 'report-html' | 'report-json') {
  try {
    const name = await api.export(kind)
    if (name) toast.success(`Saved ${name}`)
  } catch (error) {
    fail(error)
  }
}
const accents = [
  ['teal', 'Teal', '#0f766e'],
  ['blue', 'Blue', '#1f5fc4'],
  ['violet', 'Violet', '#6b3fb8'],
  ['amber', 'Amber', '#8f4f00'],
  ['rose', 'Rose', '#b02a5b'],
]
const keys = [
  ['Ctrl K', 'Find anything'],
  ['Alt 1–8', 'Switch screens'],
  ['/', 'Filter the list'],
  ['↑ ↓', 'Move in a table'],
  ['Enter', 'Open the selected row'],
  ['Ctrl B', 'Collapse the sidebar'],
  ['Esc', 'Close a panel'],
]
</script>

<template>
  <div v-if="settings" class="@container flex flex-col gap-4">
    <PageHeader
      title="Settings"
      :description="
        info?.demo
          ? 'Changes aren’t saved while you use sample data.'
          : `Saved in ${settings.path}`
      "
    />
    <div class="grid items-start gap-4 @3xl:grid-cols-[5fr_6fr]">
      <div class="flex flex-col gap-4">
        <Card>
          <CardHeader
            ><CardTitle><h2>Appearance</h2></CardTitle></CardHeader
          >
          <CardContent class="flex flex-col gap-4">
            <div class="flex items-center justify-between">
              <span>Theme</span
              ><Segmented
                label="Theme"
                :model-value="settings.theme"
                :options="[
                  { value: 'system', label: 'System' },
                  { value: 'light', label: 'Light' },
                  { value: 'dark', label: 'Dark' },
                ]"
                @update:model-value="(theme) => save({ theme })"
              />
            </div>
            <div class="flex items-center justify-between">
              <span>Accent colour</span>
              <div
                class="flex gap-2"
                role="radiogroup"
                aria-label="Accent colour"
              >
                <button
                  v-for="[id, name, color] in accents"
                  :key="id"
                  type="button"
                  role="radio"
                  :aria-checked="settings.accent === id"
                  :aria-label="name"
                  class="size-7 rounded-full ring-offset-2 ring-offset-card outline-none aria-checked:ring-2 aria-checked:ring-foreground focus-visible:ring-2 focus-visible:ring-ring"
                  :style="{ background: color }"
                  @click="save({ accent: id })"
                />
              </div>
            </div>
            <div class="flex items-center justify-between">
              <span>Row height</span
              ><Segmented
                label="Row height"
                :model-value="settings.density"
                :options="[
                  { value: 'comfortable', label: 'Comfortable' },
                  { value: 'compact', label: 'Compact' },
                ]"
                @update:model-value="(density) => save({ density })"
              />
            </div>
            <div class="flex items-center justify-between">
              <span>Sizes</span
              ><Segmented
                label="Sizes"
                :model-value="settings.units"
                :options="[
                  { value: 'binary', label: 'GiB' },
                  { value: 'decimal', label: 'GB' },
                ]"
                @update:model-value="(units) => save({ units })"
              />
            </div>
          </CardContent>
        </Card>
        <Card>
          <CardHeader
            ><CardTitle><h2>Behaviour</h2></CardTitle></CardHeader
          >
          <CardContent class="flex flex-col gap-4">
            <div class="flex items-center justify-between">
              <span>Refresh every</span>
              <Select
                :model-value="String(settings.refreshMillis)"
                @update:model-value="(v) => save({ refreshMillis: Number(v) })"
              >
                <SelectTrigger class="w-36" aria-label="Refresh every"
                  ><SelectValue
                /></SelectTrigger>
                <SelectContent
                  ><SelectItem
                    v-for="[value, label] in [
                      ['500', 'Half a second'],
                      ['1000', '1 second'],
                      ['2000', '2 seconds'],
                      ['5000', '5 seconds'],
                      ['10000', '10 seconds'],
                    ]"
                    :key="value"
                    :value="value"
                    >{{ label }}</SelectItem
                  ></SelectContent
                >
              </Select>
            </div>
            <Label class="justify-between font-normal"
              ><span>Keep running in the tray when closed</span
              ><Switch
                :model-value="settings.closeToTray"
                @update:model-value="(closeToTray) => save({ closeToTray })"
            /></Label>
            <Label class="justify-between font-normal"
              ><span
                >Desktop notifications<span
                  v-if="info && !info.notifications"
                  class="block text-xs text-muted-foreground"
                  >This desktop has no notification service.</span
                ></span
              ><Switch
                :model-value="settings.notifications"
                @update:model-value="
                  (notifications) => save({ notifications })
                "
            /></Label>
            <Label class="justify-between font-normal"
              ><span
                >Look up host names<span
                  class="block text-xs text-muted-foreground"
                  >Sends the addresses you connect to in DNS queries.</span
                ></span
              ><Switch
                :model-value="settings.resolveHosts"
                @update:model-value="(resolveHosts) => save({ resolveHosts })"
            /></Label>
          </CardContent>
        </Card>
        <Card>
          <CardHeader
            ><CardTitle><h2>Dashboard</h2></CardTitle
            ><CardDescription
              >Choose and order the Overview cards.</CardDescription
            ></CardHeader
          >
          <CardContent>
            <ul>
              <li
                v-for="card in order"
                :key="card"
                class="flex h-9 items-center gap-1"
              >
                <Label class="flex-1 font-normal"
                  ><Checkbox
                    :model-value="settings.dashboard.includes(card)"
                    @update:model-value="(on) => toggleCard(card, !!on)"
                  />{{ cards[card] }}</Label
                >
                <template v-if="settings.dashboard.includes(card)">
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    :aria-label="`Move ${cards[card]} up`"
                    :disabled="settings.dashboard[0] === card"
                    @click="move(card, -1)"
                    ><ArrowUp aria-hidden="true"
                  /></Button>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    :aria-label="`Move ${cards[card]} down`"
                    :disabled="settings.dashboard.at(-1) === card"
                    @click="move(card, 1)"
                    ><ArrowDown aria-hidden="true"
                  /></Button>
                </template>
              </li>
            </ul>
          </CardContent>
        </Card>
      </div>
      <div class="flex flex-col gap-4">
        <Card>
          <CardHeader
            ><CardTitle><h2>Event rules</h2></CardTitle
            ><CardDescription
              >Choose what to record and when to notify you.</CardDescription
            ></CardHeader
          >
          <CardContent>
            <table class="w-full">
              <thead>
                <tr class="text-xs text-muted-foreground">
                  <th class="pb-2 text-left font-medium">Event</th>
                  <th class="pb-2 text-left font-medium">Limit</th>
                  <th class="px-2 pb-2 text-center font-medium">Record</th>
                  <th class="px-2 pb-2 text-center font-medium">Notify</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="[name, label, unit] in rules"
                  :key="name"
                  class="border-t border-border/60"
                >
                  <th scope="row" class="h-11 pr-2 text-left font-normal">
                    {{ label }}
                  </th>
                  <td class="text-xs text-muted-foreground">
                    <span
                      v-if="unit"
                      class="flex items-center gap-1.5 whitespace-nowrap"
                    >
                      <Input
                        type="number"
                        min="1"
                        max="100"
                        required
                        class="h-7 w-14 px-2"
                        :aria-label="`${label} limit`"
                        :default-value="settings.rules[name].threshold"
                        @change="setNumber(name, 'threshold', $event)"
                      />{{ unit }}
                      <template v-if="settings.rules[name].critical"
                        >, critical
                        <Input
                          type="number"
                          min="1"
                          max="100"
                          required
                          class="h-7 w-14 px-2"
                          :aria-label="`${label} critical limit`"
                          :default-value="settings.rules[name].critical"
                          @change="setNumber(name, 'critical', $event)"
                        />%</template
                      >
                      <template v-if="settings.rules[name].seconds"
                        >for
                        <Input
                          type="number"
                          min="1"
                          max="3600"
                          required
                          class="h-7 w-16 px-2"
                          :aria-label="`${label} seconds`"
                          :default-value="settings.rules[name].seconds"
                          @change="setNumber(name, 'seconds', $event)"
                        />s</template
                      >
                    </span>
                  </td>
                  <td class="px-2 text-center">
                    <Switch
                      :aria-label="`Record: ${label}`"
                      :model-value="settings.rules[name].enabled"
                      @update:model-value="
                        (enabled) => setRule(name, { enabled })
                      "
                    />
                  </td>
                  <td class="px-2 text-center">
                    <Switch
                      :aria-label="`Notify: ${label}`"
                      :model-value="settings.rules[name].notify"
                      @update:model-value="
                        (notify) => setRule(name, { notify })
                      "
                    />
                  </td>
                </tr>
              </tbody>
            </table>
            <p class="mt-3 text-xs text-muted-foreground">
              Only warnings and critical events send notifications.
            </p>
          </CardContent>
        </Card>
        <Card>
          <CardHeader
            ><CardTitle><h2>Watched folders</h2></CardTitle
            ><CardDescription
              >Their size is checked every 10 minutes while Sysvira
              runs.</CardDescription
            ></CardHeader
          >
          <CardContent class="flex flex-col items-start gap-2">
            <div
              v-for="folder in settings.watchFolders"
              :key="folder"
              class="flex w-full items-center gap-2"
            >
              <span class="min-w-0 flex-1 truncate">{{ folder }}</span><Button
                variant="ghost"
                size="icon-sm"
                :aria-label="`Stop watching ${folder}`"
                @click="
                  save({
                    watchFolders: settings.watchFolders.filter(
                      (f) => f !== folder,
                    ),
                  })
                "
                ><X aria-hidden="true"
              /></Button>
            </div>
            <Button variant="outline" size="sm" @click="addFolder"
              ><FolderPlus aria-hidden="true" />Add folder</Button
            >
          </CardContent>
        </Card>
        <HubCard />
        <Card>
          <CardHeader
            ><CardTitle><h2>System report</h2></CardTitle
            ><CardDescription
              >Leaves out computer, user, network and file
              names.</CardDescription
            ></CardHeader
          >
          <CardContent class="flex gap-2"
            ><Button variant="outline" size="sm" @click="report('report-html')"
              >Save as HTML</Button
            ><Button variant="outline" size="sm" @click="report('report-json')"
              >Save as JSON</Button
            ></CardContent
          >
        </Card>
        <Card>
          <CardHeader
            ><CardTitle><h2>Keyboard</h2></CardTitle></CardHeader
          >
          <CardContent
            ><dl class="grid grid-cols-2 gap-x-6 gap-y-2">
              <div
                v-for="[key, text] in keys"
                :key="key"
                class="flex items-center justify-between"
              >
                <dt class="text-muted-foreground">{{ text }}</dt>
                <dd>
                  <Kbd>{{ key }}</Kbd>
                </dd>
              </div>
            </dl></CardContent
          >
        </Card>
        <p class="px-1 text-xs text-muted-foreground">
          Sysvira {{ info?.version }}. MIT licence. Your data stays on this
          computer unless you connect it to a hub.
        </p>
      </div>
    </div>
  </div>
</template>
