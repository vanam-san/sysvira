import { computed, watch, type Component } from 'vue'
import { Activity, Bell, Radio, Server, Settings } from '@lucide/vue'
import { fail } from '@/lib/ui'
import { hub } from './api'
import {
  can,
  machines,
  openAlerts,
  refresh,
  requests,
  route,
  session,
  trouble,
  troubled,
  welcome,
} from './store'
import AgentsView from './views/AgentsView.vue'
import AlertsView from './views/AlertsView.vue'
import EventsView from './views/EventsView.vue'
import MachinesView from './views/MachinesView.vue'
import MachineView from './views/MachineView.vue'
import RulesView from './views/RulesView.vue'

interface Screen {
  title: string
  icon: Component
  view: Component
  admin?: boolean
  badge?: () => number
  word?: string
}

/**
 * The hub's screens and connection, for a browser and for the desktop app.
 * Each has its own settings screen. In a browser only administrators need one.
 */
export function useHub(options: {
  settings: Component
  settingsForAll?: boolean
  every: () => number
}) {
  const menu: Record<string, Screen> = {
    machines: { title: 'Machines', icon: Server, view: MachinesView },
    alerts: {
      title: 'Alerts',
      icon: Bell,
      view: AlertsView,
      badge: () => openAlerts.value,
      word: 'open',
    },
    events: { title: 'Events', icon: Activity, view: EventsView },
    agents: {
      title: 'Agents',
      icon: Radio,
      view: AgentsView,
      admin: true,
      badge: () => requests.value.length,
      word: 'waiting',
    },
    settings: {
      title: 'Settings',
      icon: Settings,
      view: options.settings,
      admin: !options.settingsForAll,
    },
  }
  const more: Record<string, { view: Component; parent: string }> = {
    machine: { view: MachineView, parent: 'machines' },
    rules: { view: RulesView, parent: 'alerts' },
  }
  const names = computed(() =>
    Object.keys(menu).filter((n) => !menu[n].admin || can('everything')),
  )
  const parent = computed(() => {
    const name = more[route.value[0]]?.parent ?? route.value[0]
    return names.value.includes(name) ? name : 'machines'
  })
  const current = computed(
    () => more[route.value[0]]?.view ?? menu[parent.value].view,
  )
  const online = computed(() => machines.value.filter((m) => m.online).length)
  const inside = computed(() => !!session.value?.signedIn && !welcome.value)

  let retry = 0
  /** Asks the hub who is signed in, and tries again while it's silent. */
  async function check() {
    clearTimeout(retry)
    try {
      session.value = await hub.session()
      trouble.value = ''
    } catch (error) {
      troubled(error)
      if (trouble.value === 'offline') retry = window.setTimeout(check, 3000)
    }
  }
  const stop = () => clearTimeout(retry)

  let timer = 0
  watch(
    inside,
    (now) => {
      clearTimeout(timer)
      if (!now) return
      const tick = async () => {
        clearTimeout(timer)
        await refresh()
        if (inside.value) timer = window.setTimeout(tick, options.every())
      }
      void tick()
    },
    { immediate: true },
  )
  async function leave() {
    try {
      await hub.logout()
      await check()
    } catch (error) {
      fail(error)
    }
  }
  return { menu, names, parent, current, online, inside, check, stop, leave }
}
