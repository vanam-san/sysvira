// @vitest-environment happy-dom
import { expect, test } from 'vitest'
import { add, code, colours } from './format'

test('an app keeps its colour when others come and go', () => {
  const pick = colours()
  expect(pick(['a', 'b', 'c', 'Other'])).toEqual({
    a: '--app-1',
    b: '--app-2',
    c: '--app-3',
    Other: '--app-other',
  })
  const next = pick(['c', 'd', 'b'])
  expect(next).toEqual({ c: '--app-3', d: '--app-1', b: '--app-2' })
  expect(Object.values(pick(['1', '2', '3', '4', '5', '6']))).toHaveLength(6)
})

test('a missing reading is not zero', () => {
  expect(add(null, 3)).toBeNull()
  expect(add(0, 3)).toBe(3)
})

test('codes are shown in two groups', () => {
  expect(code('048213')).toBe('048 213')
})
