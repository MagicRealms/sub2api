import { describe, expect, it } from 'vitest'
import type { AccountDisplayItem as Row } from '@/api/admin/accounts'
import { afterDrag, arrange, primaryGroup, shiftRows } from '../accountOrder'

const group = (id: number, fallback = false) => ({ id, name: String(id), fallback })
function row(id: number, platform: string, groups: Row['groups']): Row {
  return { id, name: String(id), name_position: 6 - id, platform, groups, status: 'active', schedulable: true }
}
const rows = [
  row(1, 'b', [group(3, true), group(1)]),
  row(2, 'a', [group(2)]),
  row(3, 'b', [group(3, true)]),
  row(4, 'a', [group(1), group(2)]),
  row(5, 'c', []),
]
const ids = (items: Row[]) => items.map(x => x.id)
describe('personal account order', () => {
  it('uses the first regular group and keeps fallback-only accounts out of the group blocks', () => {
    expect(primaryGroup(rows[0])?.id).toBe(1)
    expect(ids(arrange(rows, 'group'))).toEqual([1, 4, 2, 3, 5])
  })
  it('groups stably by platform while preserving original rows and server name order', () => {
    expect(ids(arrange(rows, 'platform'))).toEqual([1, 3, 2, 4, 5])
    expect(ids(arrange(rows, 'name'))).toEqual([5, 4, 3, 2, 1])
    expect(ids(rows)).toEqual([1, 2, 3, 4, 5])
  })
  it('moves non-contiguous selections as a stable block to either end', () => {
    const picked = new Set([4, 2])
    expect(ids(shiftRows(rows, picked, 'top'))).toEqual([2, 4, 1, 3, 5])
    expect(ids(shiftRows(rows, picked, 'bottom'))).toEqual([1, 3, 5, 2, 4])
  })
  it('moves each block by one step and respects both ends', () => {
    expect(ids(shiftRows(rows, new Set([2, 3, 5]), 'up'))).toEqual([2, 3, 1, 5, 4])
    expect(ids(shiftRows(rows, new Set([1, 2, 5]), 'down'))).toEqual([3, 1, 2, 4, 5])
    expect(shiftRows(rows, new Set([1]), 'up')).toEqual(rows)
  })
  it('drops a selection at the dragged position without losing or duplicating accounts', () => {
    const sorted = [rows[3], rows[0], rows[1], rows[2], rows[4]]
    expect(ids(afterDrag(rows, sorted, new Set([4, 2]), 4))).toEqual([2, 4, 1, 3, 5])
    expect(afterDrag(rows, sorted, new Set([1, 3]), 4)).toBe(sorted)
  })
})
