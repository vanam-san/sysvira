import { computed, shallowRef } from 'vue'
import { Events } from '@wailsio/runtime'
import { useApp } from '@/hub/api'
import { useHub } from '@/hub/screens'
import { go as goHub, reset, route, session, trouble } from '@/hub/store'
import HubSettingsView from '@/views/HubSettingsView.vue'
import { api, type HubLink } from './api'
import { info, side } from './store'
import { fail } from './ui'
import { compareVersions } from './version'

useApp((method, path, body) => api.hubRequest(method, path, body))

export const link = shallowRef<HubLink>()
export const hubScreens = useHub({
  settings: HubSettingsView,
  settingsForAll: true,
  // The number on the switch may lag a little while the hub isn't shown.
  every: () => (side.value === 'hub' ? 2000 : 10_000),
})

export const versions = computed(() =>
  compareVersions(session.value?.version, info.value?.version),
)
/** Whether the hub's own screens can be shown. */
export const usable = computed(
  () =>
    hubScreens.inside.value &&
    trouble.value !== 'identity' &&
    versions.value !== 'incompatible',
)

export const showHub = (page?: string) =>
  goHub(...(page ? [page] : route.value))

/** Reads which hub is connected and starts talking to it. */
export async function openLink() {
  hubScreens.stop()
  reset()
  link.value = await api.hubLink()
  if (link.value.address) await hubScreens.check()
}
export async function trustHub(address: string, fingerprint: string) {
  await api.trustHub(address, fingerprint)
  goHub('machines')
  await openLink()
}
export async function forgetHub() {
  try {
    await api.forgetHub()
    await openLink()
  } catch (error) {
    fail(error)
  }
}
export const openInBrowser = () => api.openHubInBrowser().catch(fail)

export async function startHub() {
  Events.On('hub-page', (event: { data: unknown }) =>
    showHub(String(event.data)),
  )
  try {
    if (await api.startWithHub()) showHub('machines')
    await openLink()
  } catch (error) {
    fail(error)
  }
}
