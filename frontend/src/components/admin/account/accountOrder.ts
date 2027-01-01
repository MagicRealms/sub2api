import type { AccountDisplayItem } from '@/api/admin/accounts'

type Row = AccountDisplayItem
export type Move = 'top' | 'up' | 'down' | 'bottom'

export const primaryGroup = (row: Row) => row.groups.find(group => !group.fallback)

// Keep the first occurrence of each platform/group and the relative order
// inside every block. Fallback-only accounts stay at the end of group sorting.
export function arrange(rows: Row[], by: 'platform' | 'group' | 'name'): Row[] {
  if (by === 'name') return [...rows].sort((a, b) => a.name_position - b.name_position)
  const blocks = new Map<number | string, Row[]>()
  const ungrouped: Row[] = []
  for (const row of rows) {
    const key = by === 'platform' ? row.platform : primaryGroup(row)?.id
    if (key == null) {
      ungrouped.push(row)
      continue
    }
    if (!blocks.has(key)) blocks.set(key, [])
    blocks.get(key)!.push(row)
  }
  return [...blocks.values()].flat().concat(ungrouped)
}

export function shiftRows(rows: Row[], selected: Set<number>, action: Move): Row[] {
  const picked = (row: Row) => selected.has(row.id)
  if (action === 'top' || action === 'bottom') {
    const block = rows.filter(picked)
    const rest = rows.filter(row => !picked(row))
    return action === 'top' ? block.concat(rest) : rest.concat(block)
  }
  const result = [...rows]
  if (action === 'down') result.reverse()
  for (let i = 1; i < result.length; i++) {
    if (picked(result[i]) && !picked(result[i - 1])) {
      const prev = result[i - 1]
      result[i - 1] = result[i]
      result[i] = prev
    }
  }
  return action === 'down' ? result.reverse() : result
}

// Sortable moves the grabbed row. A selection travels with it as one block.
export function afterDrag(rows: Row[], sorted: Row[], selected: Set<number>, dragged?: number): Row[] {
  if (dragged == null || !selected.has(dragged) || selected.size < 2) return sorted
  const block = rows.filter(row => selected.has(row.id))
  return sorted.flatMap(row => row.id === dragged ? block : selected.has(row.id) ? [] : [row])
}
