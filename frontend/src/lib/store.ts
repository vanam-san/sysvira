import { computed, onScopeDispose, ref, shallowRef, watchEffect } from 'vue'
import { usePreferredDark } from '@vueuse/core'
import { toast } from 'vue-sonner'
import { api, type AppInfo, type Overview, type Settings } from './api'

export const pages = [
  'overview',
  'processes',
  'disk',
  'network',
  'events',
  'startup',
  'settings',
] as const
export type Page = (typeof pages)[number]

const first = location.hash.slice(1) as Page
export const page = ref<Page>(pages.includes(first) ? first : 'overview')
export const compact = ref(false)
export const info = shallowRef<AppInfo>()
/** True in the live demo, which runs in a web page with sample data. */
export const web = computed(() => info.value?.system === 'web')
export const settings = shallowRef<Settings>()
export const overview = shallowRef<Overview>()
/** Minutes of history in the overview charts. */
export const range = ref(5)
/** Set when the backend can't be reached, so stale numbers aren't trusted. */
export const offline = ref(false)
/** Another screen can ask Processes to open one process. */
export const focusPID = ref<number>()

export function go(next: Page) {
  page.value = next
  history.replaceState(null, '', `#${next}`)
}

export function openProcess(pid: number) {
  if (!pid) return
  focusPID.value = pid
  go('processes')
}

export function fail(error: unknown) {
  const text = error instanceof Error ? error.message : String(error)
  toast.error(
    text ? text[0].toUpperCase() + text.slice(1) : 'Something went wrong',
  )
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

/** Runs work now and again after each interval, without overlapping calls. */
export function poll(work: () => Promise<void>, interval: () => number) {
  let timer = 0
  let stopped = false
  const tick = async () => {
    try {
      await work()
      offline.value = false
    } catch {
      offline.value = true
    }
    if (!stopped) timer = window.setTimeout(tick, interval())
  }
  void tick()
  onScopeDispose(() => {
    stopped = true
    clearTimeout(timer)
  })
}

const systemDark = usePreferredDark()
export const dark = computed(() =>
  settings.value?.theme === 'dark'
    ? true
    : settings.value?.theme === 'light'
      ? false
      : systemDark.value,
)

watchEffect(() => {
  const root = document.documentElement
  root.classList.toggle('dark', dark.value)
  root.style.colorScheme = dark.value ? 'dark' : 'light'
  root.dataset.accent = settings.value?.accent ?? 'teal'
  root.dataset.density = settings.value?.density ?? 'comfortable'
})

export async function setCompact(on: boolean) {
  compact.value = on
  await api.setCompact(on)
}
