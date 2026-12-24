// @vitest-environment happy-dom
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'

vi.mock('@/lib/api', () => ({ api: {} }))
const { default: DataTable } = await import('./DataTable.vue')
const { default: Meter } = await import('./Meter.vue')
const { default: StatusNote } = await import('./StatusNote.vue')

const rows = Array.from({ length: 5000 }, (_, id) => ({
  id,
  name: `item ${id}`,
}))
const table = () =>
  mount(DataTable as never, {
    props: {
      rows,
      columns: [
        { id: 'id', header: 'ID', accessorKey: 'id' },
        { id: 'name', header: 'Name', accessorKey: 'name' },
      ],
      rowKey: (row: { id: number }) => String(row.id),
      label: 'Items',
      selected: '3',
    } as never,
  })

describe('DataTable', () => {
  it('renders only the visible part of 5,000 rows', () => {
    const view = table()
    expect(view.findAll('[aria-rowindex]').length).toBeLessThan(60)
    expect(view.get('[role=grid]').attributes('aria-rowcount')).toBe('5001')
  })
  it('sorts from the header and reports the order', async () => {
    const view = table()
    await view.get('button').trigger('click')
    await view.get('button').trigger('click')
    expect(view.get('[role=columnheader]').attributes('aria-sort')).toBe(
      'descending',
    )
    expect(view.get('[role=gridcell]').text()).toBe('4999')
  })
  it('moves with the arrow keys and opens with Enter', async () => {
    const view = table()
    await view.get('[role=grid]').trigger('keydown', { key: 'ArrowDown' })
    await view.get('[role=grid]').trigger('keydown', { key: 'Enter' })
    expect(view.emitted('select')).toEqual([
      [rows[4], false],
      [rows[3], true],
    ])
  })
})

describe('missing data', () => {
  it('is announced as unavailable, not zero', () => {
    expect(
      mount(Meter, { props: { value: null, label: 'CPU' } }).attributes(
        'aria-valuetext',
      ),
    ).toBe('Unavailable')
  })
  it('explains the state', () => {
    const note = mount(StatusNote, {
      props: {
        status: {
          state: 'permission_required',
          detail: 'Join the group.',
        } as never,
      },
    })
    expect(note.text()).toContain('Permission required. Join the group.')
    expect(
      mount(StatusNote, {
        props: { status: { state: 'available', detail: '' } as never },
      }).text(),
    ).toBe('')
  })
})
