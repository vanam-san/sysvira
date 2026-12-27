import { computed, ref, shallowRef } from 'vue'
import {
  ApiError,
  hub,
  inApp,
  whenSignedOut,
  type HubAlert,
  type Session,
  type State,
} from './api'

export const session = shallowRef<Session>()
export const state = shallowRef<State>()
export const alerts = shallowRef<HubAlert[]>()

export const can = (role: 'acknowledge' | 'everything') =>
  session.value?.role === 'everything' || session.value?.role === role

/** Why the hub can't be used right now. */
export const trouble = ref<'' | 'offline' | 'identity'>('')
export const troubled = (error: unknown) => {
  const code = error instanceof ApiError ? error.code : ''
  trouble.value = code === 'identity' ? 'identity' : 'offline'
}

/** The address after the #, split into parts such as ['machine', 'web01']. */
export const route = ref<string[]>(['machines'])
function read() {
  const text = location.hash.replace(/^#\/?/, '')
  // A welcome link holds a secret, so it leaves the address bar at once.
  if (text.startsWith('welcome=')) {
    welcome.value = text.slice(8)
    history.replaceState(null, '', location.pathname)
    route.value = ['machines']
    return
  }
  // The desktop app's own screens have addresses without a slash.
  if (location.hash && !location.hash.startsWith('#/')) return
  route.value = text
    ? text.split('/').map((part) => {
        try {
          return decodeURIComponent(part)
        } catch {
          return part
        }
      })
    : ['machines']
}
export const welcome = ref('')
read()
window.addEventListener('hashchange', read)

export const link = (...parts: string[]) =>
  `#/${parts.map(encodeURIComponent).join('/')}`
export const go = (...parts: string[]) => (location.hash = link(...parts))

export const machines = computed(() => state.value?.machines ?? [])
export const machineName = (id: string) =>
  machines.value.find((m) => m.id === id)?.name ??
  alerts.value?.find((a) => a.machine === id)?.machineName ??
  'a removed machine'
export const requests = computed(() => state.value?.requests ?? [])
export const openAlerts = computed(
  () => alerts.value?.filter((a) => a.state === 'open').length ?? 0,
)

whenSignedOut(() => {
  if (session.value)
    session.value = { ...session.value, signedIn: false, role: '', name: '' }
  state.value = undefined
  alerts.value = undefined
})

/** Forgets everything about one hub before the app shows another. */
export function reset() {
  session.value = undefined
  state.value = undefined
  alerts.value = undefined
  trouble.value = ''
  seen = -1
}

let seen = -1
let started = 0
export async function refresh() {
  try {
    const [now, list] = await Promise.all([
      hub.state(Math.max(seen, 0)),
      hub.alerts(),
    ])
    // Numbers start again when the hub restarts. Old notices aren't news.
    if (seen >= 0 && now.started === started) now.notices.forEach(tell)
    seen = now.notice
    started = now.started
    state.value = now
    alerts.value = list
    trouble.value = ''
  } catch (error) {
    if (!(error instanceof ApiError && error.status === 401)) troubled(error)
  }
}

export const canNotify = 'Notification' in window && window.isSecureContext
export const permission = ref(canNotify ? Notification.permission : 'denied')
export async function allowNotifications() {
  if (canNotify) permission.value = await Notification.requestPermission()
}

function tell(notice: State['notices'][number]) {
  // The desktop app's own program notifies, also while its window is closed.
  if (inApp || permission.value !== 'granted') return
  try {
    const shown = new Notification(notice.title, {
      body: notice.detail,
      icon: '/icon.svg',
      tag: `${notice.kind}-${notice.target}`,
    })
    shown.onclick = () => {
      window.focus()
      go(notice.kind === 'request' ? 'agents' : 'alerts')
      shown.close()
    }
  } catch {
    // Phones only allow notifications from a service worker.
  }
}
