import type { ProcessRow } from './api'

export type TreeRow = ProcessRow & { depth: number; children: number }

interface Options {
  tree: boolean
  collapsed: Set<number>
  pinned: string[]
  sort?: { id: string; desc: boolean }
}

/** Puts pinned names first, or nests children below their parents. */
export function arrange(rows: ProcessRow[], options: Options): TreeRow[] {
  if (!options.tree) {
    const flat = rows.map((row) => ({ ...row, depth: 0, children: 0 }))
    if (!options.pinned.length) return flat
    return flat.sort(
      (a, b) =>
        Number(options.pinned.includes(b.name)) -
        Number(options.pinned.includes(a.name)),
    )
  }
  const byPID = new Map(rows.map((row) => [row.pid, row]))
  const children = new Map<number, ProcessRow[]>()
  const roots: ProcessRow[] = []
  for (const row of rows) {
    const parent = byPID.get(row.parent)
    // A parent that started later is a reused PID, not the real parent.
    if (!parent || parent.pid === row.pid || parent.started > row.started)
      roots.push(row)
    else children.set(parent.pid, [...(children.get(parent.pid) ?? []), row])
  }
  const order = compare(options.sort)
  const result: TreeRow[] = []
  const visit = (row: ProcessRow, depth: number) => {
    const below = children.get(row.pid) ?? []
    result.push({ ...row, depth, children: below.length })
    if (!options.collapsed.has(row.pid))
      for (const child of [...below].sort(order)) visit(child, depth + 1)
  }
  for (const root of [...roots].sort(order)) visit(root, 0)
  return result
}

function compare(sort?: { id: string; desc: boolean }) {
  const id = (sort?.id ?? 'pid') as keyof ProcessRow
  const direction = sort?.desc ? -1 : 1
  return (a: ProcessRow, b: ProcessRow) => {
    const x = a[id] ?? -1
    const y = b[id] ?? -1
    return (
      (typeof x === 'string'
        ? x.localeCompare(String(y))
        : Number(x) - Number(y)) * direction || a.pid - b.pid
    )
  }
}
