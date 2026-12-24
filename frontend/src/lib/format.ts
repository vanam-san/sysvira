import { settings } from './store'

const binary = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
const decimal = ['B', 'kB', 'MB', 'GB', 'TB', 'PB']

/** Shown wherever a reading isn't available. Zero is never used for that. */
export const missing = '—'

export function bytes(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) return missing
  const base = settings.value?.units === 'decimal' ? 1000 : 1024
  const units = base === 1000 ? decimal : binary
  let size = Math.abs(value)
  let unit = 0
  while (size >= base && unit < units.length - 1) {
    size /= base
    unit++
  }
  const digits = unit === 0 || size >= 100 ? 0 : 1
  return `${value < 0 ? '−' : ''}${size.toFixed(digits)} ${units[unit]}`
}

export function rate(value: number | null | undefined): string {
  return value == null ? missing : `${bytes(value)}/s`
}

export function percent(value: number | null | undefined, digits = 0): string {
  return value == null || !Number.isFinite(value)
    ? missing
    : `${value.toFixed(digits)}%`
}

export function number(value: number | null | undefined): string {
  return value == null ? missing : value.toLocaleString('en')
}

export function duration(seconds: number | null | undefined): string {
  if (seconds == null) return missing
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days) return `${days}d ${hours}h`
  if (hours) return `${hours}h ${minutes}m`
  if (minutes) return `${minutes}m ${Math.floor(seconds % 60)}s`
  return `${Math.floor(seconds)}s`
}

const clock = new Intl.DateTimeFormat('en-GB', {
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
})
const day = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
})
const full = new Intl.DateTimeFormat('en-GB', {
  dateStyle: 'medium',
  timeStyle: 'short',
})

export const time = (value: number) => clock.format(value)
export const dateTime = (value: number) =>
  value ? full.format(value) : missing
export const shortDate = (value: number) =>
  new Date(value).toDateString() === new Date().toDateString()
    ? clock.format(value)
    : day.format(value)

export function capital(text: string): string {
  return text ? text[0].toUpperCase() + text.slice(1) : missing
}
