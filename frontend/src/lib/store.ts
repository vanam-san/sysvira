import { ref, shallowRef, watch } from 'vue'
import { useLocalStorage } from '@vueuse/core'
import {
  api,
  type Alert,
  type AppInfo,
  type Overview,
  type Settings,
} from './api'
import { fail, look } from './ui'

export { dark, fail, offline, poll } from './ui'

export const pages = [
  'overview',
  'processes',
  'disk',
  'network',
  'alerts',
  'events',
  'startup',
  'settings',
] as const
export type Page = (typeof pages)[number]

/** The screen that was open last, so the app starts there again. */
const place = useLocalStorage('place', '')
if (!location.hash && place.value) location.hash = place.value
const known = (hash: string) => pages.find((p) => hash === `#${p}`)
export const page = ref<Page>(known(location.hash) ?? 'overview')
/** The hub's screens have addresses that start with #/. */
export const side = ref<'pc' | 'hub'>(
  location.hash.startsWith('#/') ? 'hub' : 'pc',
)
window.addEventListener('hashchange', () => {
  const own = known(location.hash)
  if (own) page.value = own
  else if (!location.hash.startsWith('#/')) return
  side.value = own ? 'pc' : 'hub'
  place.value = location.hash
})
export const compact = ref(false)
export const info = shallowRef<AppInfo>()
export const settings = shallowRef<Settings>()
export const overview = shallowRef<Overview>()
export const alerts = shallowRef<Alert[]>()
/** Minutes of history in the overview charts. */
export const range = ref(5)
/** Another screen can ask Processes to open one process. */
export const focusPID = ref<number>()

export function go(next: Page) {
  page.value = next
  side.value = 'pc'
  place.value = `#${next}`
  history.replaceState(null, '', place.value)
}

export function openProcess(pid: number) {
  if (!pid) return
  focusPID.value = pid
  go('processes')
}

export async function save(change: Partial<Settings>) {
  if (!settings.value) return
  const previous = settings.value
  settings.value = { ...previous, ...change }
  try {
    settings.value = await api.saveSettings(settings.value)
  } catch (error) {
    settings.value = previous
    fail(error)
  }
}

watch(settings, (now) => {
  if (!now) return
  look.theme = now.theme
  look.accent = now.accent
  look.density = now.density
  look.units = now.units
})

export async function setCompact(on: boolean) {
  compact.value = on
  await api.setCompact(on)
}
