import { describe, expect, it } from 'vitest'
import { pageUsage, usageAmount } from '../accountUsageDisplay'

describe('page usage', () => {
  const entry = { requests: 10, tokens: 1000, cost: 3, user_cost: 1 }
  const stats = { 1: entry, 2: entry, 3: entry }
  it('sums only visible accounts and keeps billing amounts separate', () => {
    expect(pageUsage([{ id: 2 }, { id: 3 }], stats)).toEqual({ requests: 20, tokens: 2000, cost: 6, userCost: 2 })
  })
  it('never treats missing stats or an absent field as zero', () => {
    expect(pageUsage([{ id: 2 }, { id: 4 }], stats)).toBeNull()
    expect(pageUsage([{ id: 1 }, { id: 4 }], { ...stats, 4: { ...entry, user_cost: undefined } })?.userCost).toBeNull()
    expect(usageAmount(undefined)).toBe('—')
    expect(usageAmount(0)).toBe('$0.00')
    expect(usageAmount(0.00000012)).toBe('<$0.000001')
    expect(usageAmount(0.00000012, true)).toBe('$0.00000012')
  })
})
