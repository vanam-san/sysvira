import { computed, onScopeDispose, ref, shallowRef } from 'vue'
import type { Status } from '@/lib/api'
import { ApiError, hub } from './api'

/** Asks a machine for a list again and again while the screen is open. */
export function useLive<T extends object>(
  machine: string,
  kind: string,
  every: number,
) {
  const data = shallowRef<T>()
  const paused = ref(false)
  const problem = shallowRef<ApiError>()
  const at = ref(0)
  let timer = 0
  let stopped = false
  const tick = async () => {
    if (!paused.value || !data.value) {
      try {
        const now = await hub.list<T>(machine, kind)
        data.value = now
        at.value = Date.now()
        problem.value = undefined
      } catch (error) {
        if (error instanceof ApiError) problem.value = error
      }
    }
    // What a machine shares rarely changes, so asking often is a waste.
    if (!stopped)
      timer = window.setTimeout(
        tick,
        problem.value?.code === 'notshared' ? 30_000 : every,
      )
  }
  void tick()
  onScopeDispose(() => {
    stopped = true
    clearTimeout(timer)
  })
  const status = computed<Status | undefined>(() =>
    !problem.value
      ? undefined
      : problem.value.code === 'notshared'
        ? {
            state: 'permission_required' as Status['state'],
            detail:
              'This machine doesn’t share this. An administrator of that machine can turn it on there.',
          }
        : {
            state: 'temporarily_unavailable' as Status['state'],
            detail: problem.value.message.replace(/^./, (c) => c.toUpperCase()),
          },
  )
  return { data, paused, problem, status, at }
}
