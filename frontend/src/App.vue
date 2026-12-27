<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, type Component } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import {
  Activity,
  Bell,
  CircleCheck,
  CloudOff,
  ExternalLink,
  HardDrive,
  LayoutDashboard,
  ListTree,
  LogOut,
  Moon,
  Network,
  PictureInPicture2,
  Rocket,
  Search,
  Server,
  Settings,
  ShieldCheck,
  Sun,
} from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from '@/components/ui/command'
import { Kbd } from '@/components/ui/kbd'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import SideSwitch from '@/components/SideSwitch.vue'
import { machines, session, trouble } from '@/hub/store'
import { api, type ProcessRow } from '@/lib/api'
import { percent } from '@/lib/format'
import {
  hubScreens,
  link,
  openInBrowser,
  showHub,
  startHub,
  usable,
} from '@/lib/hub'
import {
  alerts,
  compact,
  dark,
  go,
  info,
  offline,
  openProcess,
  overview,
  page,
  pages,
  poll,
  range,
  save,
  setCompact,
  settings,
  side,
  type Page,
} from '@/lib/store'
import AlertsView from '@/views/AlertsView.vue'
import CompactView from '@/views/CompactView.vue'
import DiskView from '@/views/DiskView.vue'
import EventsView from '@/views/EventsView.vue'
import HubView from '@/views/HubView.vue'
import NetworkView from '@/views/NetworkView.vue'
import OverviewView from '@/views/OverviewView.vue'
import ProcessesView from '@/views/ProcessesView.vue'
import SettingsView from '@/views/SettingsView.vue'
import StartupView from '@/views/StartupView.vue'

const screens: Record<
  Page,
  { title: string; icon: Component; view: Component; scroll?: boolean }
> = {
  overview: {
    title: 'Overview',
    icon: LayoutDashboard,
    view: OverviewView,
    scroll: true,
  },
  processes: { title: 'Processes', icon: ListTree, view: ProcessesView },
  disk: { title: 'Disk', icon: HardDrive, view: DiskView },
  network: { title: 'Network', icon: Network, view: NetworkView },
  alerts: { title: 'Alerts', icon: Bell, view: AlertsView },
  events: { title: 'Events', icon: Activity, view: EventsView },
  startup: { title: 'Startup', icon: Rocket, view: StartupView },
  settings: {
    title: 'Settings',
    icon: Settings,
    view: SettingsView,
    scroll: true,
  },
}
const current = computed(() => screens[page.value])
const onHub = computed(() => side.value === 'hub')
const { menu, names, parent, online, inside, leave } = hubScreens
void startHub()
/** The menu of the side that is shown. The hub's needs a sign-in first. */
const items = computed(() =>
  onHub.value
    ? usable.value
      ? names.value.map((name) => ({
          name,
          ...menu[name],
          count: menu[name].badge?.() ?? 0,
          active: parent.value === name,
          open: () => showHub(name),
        }))
      : []
    : pages.map((name) => ({
        name,
        ...screens[name],
        count: name === 'alerts' ? open.value : 0,
        word: 'open',
        active: page.value === name,
        open: () => go(name),
      })),
)
const sidebar = useLocalStorage('sidebar', true)
const palette = ref(false)
const found = ref<ProcessRow[]>([])

poll(
  async () => {
    if (!settings.value) {
      const [now, loaded] = await Promise.all([api.info(), api.settings()])
      info.value = now
      settings.value = loaded
    }
    overview.value = await api.overview(compact.value ? 1 : range.value)
  },
  () => Math.max(500, settings.value?.refreshMillis ?? 1000),
)

poll(
  async () => {
    alerts.value = await api.alerts()
  },
  () => 2000,
)
const open = computed(
  () => alerts.value?.filter((a) => a.state === 'open').length ?? 0,
)

async function openPalette() {
  palette.value = true
  found.value = (
    await api.processes().catch(() => ({ rows: [] as ProcessRow[] }))
  ).rows
    .slice()
    .sort((a, b) => (b.cpu ?? 0) - (a.cpu ?? 0))
    .slice(0, 300)
}
function run(action: () => void) {
  palette.value = false
  action()
}
function keys(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    if (palette.value) palette.value = false
    else void openPalette()
  } else if (
    event.altKey &&
    !event.ctrlKey &&
    /^Digit[1-8]$/.test(event.code)
  ) {
    event.preventDefault()
    items.value[Number(event.code.slice(5)) - 1]?.open()
  }
}
onMounted(() => window.addEventListener('keydown', keys))
onUnmounted(() => window.removeEventListener('keydown', keys))
const toggleTheme = () => save({ theme: dark.value ? 'light' : 'dark' })
</script>

<template>
  <CompactView v-if="compact" />
  <SidebarProvider
    v-else
    v-model:open="sidebar"
    class="h-dvh min-h-0"
    style="--sidebar-width: 13rem"
  >
    <a
      href="#content"
      class="sr-only focus:not-sr-only focus:absolute focus:z-50 focus:m-2 focus:rounded-md focus:bg-primary focus:px-3 focus:py-2 focus:text-primary-foreground"
      @click.prevent="($refs.content as HTMLElement).focus()"
      >Skip to content</a
    >
    <Sidebar collapsible="icon" role="region" aria-label="Sidebar">
      <SidebarHeader
        class="h-12 justify-center px-4 py-0 group-data-[collapsible=icon]:px-3"
      >
        <div class="flex items-center gap-2 overflow-hidden">
          <div
            class="grid size-6 shrink-0 place-items-center rounded-md bg-primary text-primary-foreground"
          >
            <ShieldCheck class="size-4" aria-hidden="true" />
          </div>
          <span class="font-semibold tracking-tight">Sysvira</span>
        </div>
      </SidebarHeader>
      <div class="p-2"><SideSwitch /></div>
      <SidebarContent>
        <SidebarGroup v-if="items.length">
          <SidebarGroupContent>
            <nav aria-label="Main">
              <SidebarMenu class="gap-1">
                <SidebarMenuItem v-for="item in items" :key="item.name">
                  <SidebarMenuButton
                    :is-active="item.active"
                    :tooltip="item.title"
                    :aria-current="item.active ? 'page' : undefined"
                    @click="item.open()"
                  >
                    <component :is="item.icon" aria-hidden="true" /><span>{{
                      item.title
                    }}</span>
                  </SidebarMenuButton>
                  <SidebarMenuBadge v-if="item.count"
                    >{{ item.count
                    }}<span class="sr-only"> {{ item.word }}</span>
                  </SidebarMenuBadge>
                </SidebarMenuItem>
              </SidebarMenu>
            </nav>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>
      <SidebarFooter
        class="tabular gap-1 p-4 text-xs text-muted-foreground group-data-[collapsible=icon]:hidden"
      >
        <template v-if="onHub">
          <template v-if="usable">
            <p>{{ online }} of {{ machines.length }} machines online</p>
            <p class="truncate">Signed in as {{ session?.name }}</p>
          </template>
          <p v-else>
            {{ link?.address ? 'Not signed in' : 'No hub connected' }}
          </p>
        </template>
        <template v-else>
          <p class="flex justify-between">
            <span>CPU</span
            ><span class="font-medium text-foreground">{{
              percent(overview?.cpu)
            }}</span>
          </p>
          <p class="flex justify-between">
            <span>Memory</span
            ><span class="font-medium text-foreground">{{
              percent(
                overview?.memory
                  ? (100 * overview.memory.used) / overview.memory.total
                  : null,
              )
            }}</span>
          </p>
        </template>
      </SidebarFooter>
    </Sidebar>
    <SidebarInset class="min-w-0 overflow-hidden">
      <header class="flex h-12 shrink-0 items-center gap-2 border-b px-4">
        <SidebarTrigger class="-ml-1" />
        <Badge v-if="info?.demo" variant="secondary">Sample data</Badge>
        <p v-if="offline && !onHub" class="text-destructive" role="status">
          Sysvira’s backend isn’t answering. These readings may be old.
        </p>
        <div v-if="onHub" class="ml-auto flex min-w-0 items-center gap-2">
          <template v-if="link?.address">
            <span
              class="truncate text-[0.8125rem] text-muted-foreground max-md:hidden"
              >{{ session?.address ?? link.address }}</span
            >
            <span
              v-if="trouble || inside"
              class="flex shrink-0 items-center gap-1.5 text-[0.8125rem] font-medium"
              :class="trouble ? 'text-destructive' : 'text-success'"
              ><component
                :is="trouble ? CloudOff : CircleCheck"
                class="size-4"
                aria-hidden="true"
              />{{
                trouble === 'identity'
                  ? 'Blocked'
                  : trouble
                    ? 'Not connected'
                    : 'Connected'
              }}</span
            >
          </template>
          <Button v-if="inside" variant="ghost" size="sm" @click="openInBrowser"
            ><ExternalLink aria-hidden="true" />Open in browser</Button
          >
          <Button
            v-if="inside && !session?.demo"
            variant="ghost"
            size="sm"
            @click="leave"
            ><LogOut aria-hidden="true" />Sign out</Button
          >
        </div>
        <Button
          v-else
          variant="outline"
          size="sm"
          class="ml-auto w-52 justify-start text-muted-foreground"
          @click="openPalette"
          ><Search aria-hidden="true" />Find anything<Kbd class="ml-auto"
            >Ctrl K</Kbd
          ></Button
        >
        <Button
          v-if="!onHub"
          variant="ghost"
          size="icon-sm"
          aria-label="Compact window"
          @click="setCompact(true)"
          ><PictureInPicture2 aria-hidden="true"
        /></Button>
        <Button
          variant="ghost"
          size="icon-sm"
          :aria-label="dark ? 'Use light theme' : 'Use dark theme'"
          @click="toggleTheme"
          ><Sun v-if="dark" aria-hidden="true" /><Moon
            v-else
            aria-hidden="true"
        /></Button>
      </header>
      <div
        id="content"
        ref="content"
        tabindex="-1"
        class="min-h-0 flex-1 p-5 outline-none"
        :class="onHub || current.scroll ? 'overflow-auto' : 'overflow-hidden'"
      >
        <HubView v-if="onHub" />
        <component :is="current.view" v-else :key="page" />
      </div>
    </SidebarInset>
    <CommandDialog
      v-model:open="palette"
      title="Find anything"
      description="Search screens, actions and processes"
    >
      <CommandInput
        placeholder="Search screens, actions and processes"
        aria-label="Search screens, actions and processes"
      />
      <CommandList aria-label="Results">
        <CommandEmpty>Nothing matches.</CommandEmpty>
        <CommandGroup heading="Screens">
          <CommandItem
            v-for="(name, index) in pages"
            :key="name"
            :value="name"
            @select="run(() => go(name))"
            ><component :is="screens[name].icon" aria-hidden="true" />{{
              screens[name].title
            }}<CommandShortcut
              >Alt {{ index + 1 }}</CommandShortcut
            ></CommandItem
          >
          <CommandItem value="hub" @select="run(() => showHub())"
            ><Server aria-hidden="true" />Hub</CommandItem
          >
        </CommandGroup>
        <CommandGroup heading="Actions">
          <CommandItem value="theme" @select="run(toggleTheme)">{{
            dark ? 'Use light theme' : 'Use dark theme'
          }}</CommandItem>
          <CommandItem value="compact" @select="run(() => setCompact(true))"
            >Open compact window</CommandItem
          >
        </CommandGroup>
        <CommandGroup v-if="found.length" heading="Processes">
          <CommandItem
            v-for="row in found"
            :key="row.pid"
            :value="`process-${row.pid}`"
            @select="run(() => openProcess(row.pid))"
            ><span class="truncate">{{ row.name }}</span
            ><CommandShortcut>PID {{ row.pid }}</CommandShortcut></CommandItem
          >
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  </SidebarProvider>
  <Toaster :theme="dark ? 'dark' : 'light'" position="bottom-right" />
</template>
