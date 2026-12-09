import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { describe, expect, it } from 'vitest'
import type { MonitorCoverage, MonitorGroupCard, MonitorHealth } from '@/api/channelMonitorV2'
import messages from '@/i18n/locales/zh/channelMonitorV2'
import MonitorGroupCards from '../MonitorGroupCards.vue'

const coverage = { requested_start: '2026-11-08T00:00:00Z', requested_end: '2026-11-08T01:30:00Z', bucket_seconds: 300 } as MonitorCoverage
const state = (overall: string, ttft = overall): MonitorHealth => ({ overall, error_rate: overall, ttft, cache: overall, minimum_sample: 50, sample_limited: true }) as MonitorHealth
function card(groupId: number): MonitorGroupCard {
  const metrics = { error_rate: 0, success_rate: 2 / 3, cache_rate: .8, ttft: { p50_ms: 1000, p95_ms: 2000, avg_ms: 1100 }, duration: {} }
  return { group_id: groupId, group_name: `Group ${groupId}`, platform: 'openai', model: 'gpt-6.1-sol', group_success_rate: .981, has_traffic: true, has_cache_samples: true, health: state('healthy'), metrics,
    buckets: ['healthy', 'warning', 'critical'].map((s, i) => ({ bucket_start: new Date(Date.parse(coverage.requested_start) + [0, 30, 60][i]! * 60000).toISOString(), health: state(s), metrics })) } as MonitorGroupCard
}
function render(cards: MonitorGroupCard[]) {
  return mount(MonitorGroupCards, { props: { cards, coverage, healthMode: 'overall', rangeLabel: '90分钟' }, global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: messages } })], stubs: { FloatingPanel: true } } })
}
describe('MonitorGroupCards observed health', () => {
  it('displays the weighted group success rate separately from the featured model', async () => {
    const data = card(6)
    const wrapper = render([data])
    expect(wrapper.find('dt').text()).toBe('分组成功率')
    expect(wrapper.findAll('dd').map(metric => metric.text())).toEqual(['98.1%', '1.0s', '80.0%'])
    expect(wrapper.text()).not.toContain('66.7%')
    await wrapper.setProps({ cards: [{ ...data, group_success_rate: 0 }] })
    expect(wrapper.find('dd').text()).toBe('0.00%')
  })
  it('renders real observations and empty intervals without padding', () => {
    const wrapper = render([card(6)])
    expect(wrapper.findAll('.group-history .health-healthy')).toHaveLength(1)
    expect(wrapper.findAll('.group-history .health-warning')).toHaveLength(1)
    expect(wrapper.findAll('.group-history .health-critical')).toHaveLength(1)
    expect(wrapper.findAll('.group-history .health-unknown')).toHaveLength(15)
    expect(wrapper.findAll('.group-history button')).toHaveLength(18)
    expect(wrapper.text()).toContain('每格 5 分钟')
    expect(wrapper.get('.group-history button').attributes('aria-label')).toContain('网关调用')
    expect(wrapper.text()).toContain('少量样本')
  })
  it('keeps an observed sample unknown when its selected metric is unavailable', async () => {
    const data = card(6)
    data.buckets[0]!.health.ttft = 'unknown'
    const wrapper = render([data])
    await wrapper.setProps({ healthMode: 'ttft' })
    expect(wrapper.findAll('.group-history .health-unknown')).toHaveLength(16)
    expect(wrapper.findAll('.group-history .health-critical')).toHaveLength(1)
  })
  it('uses the group platform brand marks and colors, independent of health or order', async () => {
    const a = card(6), b = card(16)
    b.platform = 'anthropic'
    const wrapper = render([a, b])
    const colors = wrapper.findAll('.group-icon').map(x => x.classes().join(' '))
    expect(colors[0]).not.toBe(colors[1])
    expect(wrapper.findAll('.group-icon img')).toHaveLength(2)
    const marks = wrapper.findAll('.group-icon img').map(x => x.attributes('src'))
    expect(marks[0]).not.toBe(marks[1])
    expect(wrapper.findAll('.group-icon')[0]!.attributes('title')).toBe('OpenAI')
    expect(wrapper.findAll('.group-icon')[1]!.attributes('title')).toBe('Anthropic')
    a.health = state('critical')
    await wrapper.setProps({ cards: [b, a] })
    expect(wrapper.findAll('.group-icon').map(x => x.classes().join(' '))).toEqual([...colors].reverse())
    expect(wrapper.findAll('.group-icon img').map(x => x.attributes('src'))).toEqual([...marks].reverse())
  })
  it('does not fabricate success percentages or a healthy dot for empty groups', () => {
    const data = card(6)
    data.group_success_rate = null
    data.has_traffic = false; data.has_cache_samples = false; data.model = ''; data.buckets = []
    data.health = state('unknown')
    const wrapper = render([data])
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['—', '—', '—'])
    expect(wrapper.find('header .status-dot').classes()).toContain('health-unknown')
    expect(wrapper.findAll('.group-history button')).toHaveLength(18)
  })
  it('uses probe observations in cells without an extra probe row or invented metrics', async () => {
    const data = card(6)
    data.group_success_rate = null
    data.has_traffic = false; data.has_cache_samples = false; data.buckets = []
    data.probe_history = [{ checked_at: '2026-11-08T00:00:00Z', status: 'operational', model: 'probe-model', latency_ms: 500 }]
    const wrapper = render([data])
    expect(wrapper.findAll('.group-history .health-healthy.history-probe')).toHaveLength(1)
    expect(wrapper.findAll('.group-history .health-unknown')).toHaveLength(17)
    expect(wrapper.findAll('dd').map(x => x.text())).toEqual(['—', '—', '—'])
    expect(wrapper.text()).not.toContain('探针 · probe-model')
    expect(wrapper.find('.group-history button').attributes('aria-label')).toContain('探针 · probe-model')
    await wrapper.setProps({ cards: [{ ...data, probe_history: [...data.probe_history, { checked_at: '2026-11-08T01:00:00Z', status: 'degraded', model: 'probe-model' }] }] })
    expect(wrapper.findAll('.group-history .health-warning')).toHaveLength(1)
    await wrapper.setProps({ healthMode: 'cache' })
    expect(wrapper.findAll('.group-history .health-unknown.history-probe')).toHaveLength(2)
  })
  it('does not keep expired observations after refresh', async () => {
    const data = card(6)
    const wrapper = render([data])
    await wrapper.setProps({ cards: [{ ...data, buckets: [], has_traffic: false, group_success_rate: null }], coverage: { ...coverage, requested_start: '2026-11-08T03:00:00Z', requested_end: '2026-11-08T04:30:00Z' } })
    expect(wrapper.findAll('.group-history .health-unknown')).toHaveLength(18)
  })
})
