// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from 'vitest'

vi.mock('./api', () => ({ api: {} }))
const { bytes, duration, percent, rate } = await import('./format')
const { look } = await import('./ui')
const { arrange } = await import('./tree')
const { compareVersions } = await import('./version')
const { treemap } = await import('./treemap')
type Row = Parameters<typeof arrange>[0][number]

afterEach(() => (look.units = 'binary'))

describe('versions', () => {
  it.each([
    ['2.0.0', '2.0.4', 'same'],
    ['2.1.0', '2.0.0', 'newer'],
    ['2.0.0', '2.1.0', 'older'],
    ['3.0.0', '2.9.0', 'incompatible'],
    ['dev', '2.0.0', 'same'],
    [undefined, '2.0.0', 'same'],
  ])('compares hub %s with app %s', (hub, app, want) =>
    expect(compareVersions(hub, app)).toBe(want),
  )
})

describe('format', () => {
  it('never shows missing readings as zero', () => {
    for (const format of [bytes, rate, percent, duration]) {
      expect(format(null)).toBe('—')
      expect(format(undefined)).toBe('—')
      expect(format(0)).not.toBe('—')
    }
  })
  it('follows the unit setting', () => {
    expect(bytes(1536)).toBe('1.5 KiB')
    look.units = 'decimal'
    expect(bytes(1500)).toBe('1.5 kB')
    expect(bytes(-2_000_000)).toBe('−2.0 MB')
  })
  it('writes durations with two units', () => {
    expect(duration(59)).toBe('59s')
    expect(duration(3 * 86400 + 4 * 3600)).toBe('3d 4h')
  })
})

describe('arrange', () => {
  const row = (
    pid: number,
    parent: number,
    cpu: number | null,
    started = pid,
  ) => ({ pid, parent, cpu, started, name: `p${pid}` }) as Row
  const rows = [
    row(1, 0, 1),
    row(2, 1, 5),
    row(3, 1, 9),
    row(4, 2, null),
    row(5, 9, 2),
  ]
  const options = {
    tree: true,
    collapsed: new Set<number>(),
    pinned: [],
    sort: { id: 'cpu', desc: true },
  }

  it('nests children and sorts siblings', () => {
    const tree = arrange(rows, options)
    expect(tree.map((r) => [r.pid, r.depth])).toEqual([
      [5, 0],
      [1, 0],
      [3, 1],
      [2, 1],
      [4, 2],
    ])
  })
  it('hides the children of collapsed rows', () => {
    expect(
      arrange(rows, { ...options, collapsed: new Set([2]) }).map((r) => r.pid),
    ).toEqual([5, 1, 3, 2])
  })
  it('does not nest below a reused parent PID', () => {
    expect(
      arrange([row(1, 0, 1, 50), row(2, 1, 1, 10)], options).every(
        (r) => r.depth === 0,
      ),
    ).toBe(true)
  })
  it('puts pinned names first', () => {
    expect(
      arrange(rows, { ...options, tree: false, pinned: ['p4'] })[0].pid,
    ).toBe(4)
  })
})

describe('treemap', () => {
  it('fills the area in proportion to size', () => {
    const boxes = treemap([6, 6, 4, 3, 2, 2, 1, 0], (n) => n, 600, 400)
    expect(boxes).toHaveLength(7)
    for (const box of boxes) {
      expect(box.width * box.height).toBeCloseTo(box.item * 10_000, 3)
      expect(box.x + box.width).toBeLessThanOrEqual(600.001)
      expect(box.y + box.height).toBeLessThanOrEqual(400.001)
      expect(
        Math.max(box.width / box.height, box.height / box.width),
      ).toBeLessThan(4)
    }
  })
  it('handles empty input', () => {
    expect(treemap([], (n: number) => n, 10, 10)).toEqual([])
    expect(treemap([0], (n) => n, 10, 10)).toEqual([])
  })
})
