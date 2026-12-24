// @vitest-environment happy-dom
import { afterEach, expect, it, vi } from 'vitest'

function report(language: string) {
  vi.resetModules()
  Object.defineProperty(navigator, 'language', {
    value: language,
    configurable: true,
  })
}
afterEach(() => report('en'))

it('loads the charts when the browser reports the language as C', async () => {
  report('C')
  await import('./language')
  expect(navigator.language).toBe('en')
  await expect(import('uplot')).resolves.toBeDefined()
})

it('keeps a valid language', async () => {
  report('de-DE')
  await import('./language')
  expect(navigator.language).toBe('de-DE')
})
