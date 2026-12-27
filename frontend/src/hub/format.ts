import { duration, shortDate } from '@/lib/format'
import type { Machine, Shares } from './api'

/** Six digits are easier to compare in two groups. */
export const code = (digits: string) =>
  `${digits.slice(0, 3)} ${digits.slice(3)}`

const names: [keyof Shares, string][] = [
  ['events', 'events'],
  ['services', 'services'],
  ['apps', 'app names'],
  ['connections', 'connections'],
  ['containers', 'containers'],
]
export const shares = (given: Shares) =>
  [
    'Readings',
    ...names.filter(([key]) => given[key]).map(([, name]) => name),
  ].join(', ')

export const facts = (m: Machine) =>
  m.online
    ? `${m.os}${m.uptime == null ? '' : ` · up ${duration(m.uptime)}`}`
    : `${m.os} · last seen ${shortDate(m.seen)}`

/** Adds readings that can be missing. */
export const add = (a: number | null, b: number | null) =>
  a == null || b == null ? null : a + b

/** Gives each app a colour and keeps it while the app stays on screen. */
export function colours() {
  let slots: (string | undefined)[] = []
  return (list: string[]) => {
    slots = [0, 1, 2, 3, 4].map((i) =>
      slots[i] !== undefined && list.includes(slots[i]!) ? slots[i] : undefined,
    )
    const result: Record<string, string> = {}
    for (const name of list) {
      let slot = slots.indexOf(name)
      if (slot < 0) slot = slots.indexOf(undefined)
      if (name === 'Other' || slot < 0) {
        result[name] = '--app-other'
        continue
      }
      slots[slot] = name
      result[name] = `--app-${slot + 1}`
    }
    return result
  }
}
