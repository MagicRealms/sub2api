import { describe, expect, it } from 'vitest'
import { enabledPeriods, memberMultiplier, balance, beijingDate, example, lastDay, levelFor, preset, quote, validate, type CatalogGroup } from './rules'

const pro: CatalogGroup = { id: 10, name: 'GPT-Pro', rate_multiplier: 0.2, is_exclusive: false, status: 'active', subscription_type: 'standard' }
describe('membership pilot', () => {
  it('uses the Beijing recharge date as the first day regardless of browser timezone', () => {
    expect(beijingDate(Date.parse('2027-01-31T16:00:00Z'))).toBe('2027-02-01')
    expect(lastDay('2026-04-25','rolling')).toBe('2026-05-24')
    expect(lastDay('2026-04-25','month')).toBe('2026-04-30')
    expect(lastDay('2028-02-12','month')).toBe('2028-02-29')
    expect(lastDay('2026-12-30','rolling')).toBe('2027-01-28')
  })
  it('does not count future deposits, expired deposits, or bonuses, and groups same-day expiries', () => {
    const d = example('2027-01-02')
    expect(balance(d, 'rolling', '2027-01-02')).toEqual({score:136, end:'2027-01-05', remaining:91})
    expect(balance(d, 'month', '2027-01-02').score).toBe(91)
    expect(balance(d, 'rolling', '2027-01-06').score).toBe(91)
    expect(balance(d, 'rolling', '2027-01-01').score).toBe(45)
    expect(balance([d[0],d[0]], 'month', '2026-12-31').remaining).toBe(0)
    expect(balance(d, 'month', '2027-02-01').score).toBe(0)
  })
  it('only includes eligible, explicitly selected groups', () => {
    expect(preset([{ ...pro, is_exclusive:true }, { ...pro, status:'inactive' }, { ...pro, name:'GPT-企业级' }]).groups).toEqual([])
    expect(preset([pro]).groups).toHaveLength(1)
  })
  it('uses the highest reached threshold and never stacks or increases a rate', () => {
    const r = preset([pro])
    expect([0,19,20,50,100,136,500,1000].map(n=>levelFor(r,n))).toEqual([0,0,1,2,3,3,5,5])
    expect(quote(0.2,r.groups[0],3,10).cost).toBeCloseTo(1.92)
    expect(quote(0.2,r.groups[0],3,10).saved).toBeCloseTo(0.08)
    expect(quote(0.2,r.groups[0],3,10,0.07).saved).toBe(0)
    expect(quote(0.2,r.groups[0],3,10,0).rate).toBe(0)
    expect(quote(0.2,{ ...r.groups[0], floor:0.198 },3).rate).toBe(0.198)
    expect(quote(0.009,r.groups[0],5).rate).toBe(0.009)
    expect(quote(0,r.groups[0],5).rate).toBe(0)
  })
  it('rejects invalid edits before saving or estimating', () => {
    const r = preset([pro])
    expect(validate(r)).toBeNull()
    r.levels[1].points = r.levels[0].points
    expect(validate(r)).toBe('levels')
    r.levels[1].points = 50
    r.groups[0].discounts[4] = 1
    expect(validate(r)).toBe('offers')
    r.groups = []
    r.cooldown_months = 13
    expect(validate(r)).toBe('settings')
  })
})

describe('membership periods and prices', () => {
  it('supports old publications and rejects unusable or duplicate periods', () => {
    const rules = preset([pro])
    delete rules.enabled_cycles
    expect(enabledPeriods(rules)).toEqual(['rolling', 'month'])
    expect(validate(rules)).toBeNull()
    expect(validate({ ...rules, enabled_cycles: [] })).toBe('settings')
    expect(validate({ ...rules, enabled_cycles: ['rolling','rolling'] })).toBe('settings')
    expect(validate({ ...rules, enabled_cycles: ['month'] })).toBe('settings')
    expect(validate({ ...rules, enabled_cycles: ['month'], cycle: 'month' })).toBeNull()
  })

  it('preserves precise prices with a minimum of three decimals', () => {
    expect(memberMultiplier(0.15)).toBe('0.150×')
    expect(memberMultiplier(0.4365)).toBe('0.4365×')
    expect(memberMultiplier(0.01234567)).toBe('0.01234567×')
  })
})
