import { computed, onScopeDispose, reactive, ref, watchEffect } from 'vue'
import { usePreferredDark } from '@vueuse/core'
import { toast } from 'vue-sonner'

// Shared by the desktop app and the hub's web interface, so nothing here may
// import the desktop bindings.

export const look = reactive({
  theme: 'system',
  accent: 'teal',
  density: 'comfortable',
  units: 'binary',
})

/** Set when the backend can't be reached, so stale numbers aren't trusted. */
export const offline = ref(false)

const systemDark = usePreferredDark()
export const dark = computed(() =>
  look.theme === 'system' ? systemDark.value : look.theme === 'dark',
)

watchEffect(() => {
  const root = document.documentElement
  root.classList.toggle('dark', dark.value)
  root.style.colorScheme = dark.value ? 'dark' : 'light'
  root.dataset.accent = look.accent
  root.dataset.density = look.density
})

export function fail(error: unknown) {
  const text = error instanceof Error ? error.message : String(error)
  toast.error(
    text ? text[0].toUpperCase() + text.slice(1) : 'Something went wrong',
  )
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
