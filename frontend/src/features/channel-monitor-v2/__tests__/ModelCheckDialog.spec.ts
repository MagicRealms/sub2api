import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import messages from '@/i18n/locales/zh/channelMonitorV2'
import type { CheckReport } from '@/api/modelChecks'
import type { MarketRow } from '../market'
import CheckEvidencePanel from '../CheckEvidencePanel.vue'
import ModelCheckDialog from '../ModelCheckDialog.vue'

const api = vi.hoisted(() => ({ admin: false, remove: vi.fn(), history: vi.fn(), run: vi.fn(), quote: vi.fn(), job: vi.fn(), enroll: vi.fn() }))
vi.mock('@/api/modelChecks', () => ({ modelChecks: api }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ refreshUser: async () => {}, isAdmin: api.admin }) }))
const row = { group_id: 6, group_name: 'Demo', model: 'gpt-test' } as MarketRow
const job: CheckReport = {
  ...row,
  kind: 'svg',
  id: 'one',
  status: 'running',
  at: new Date().toISOString(),
  duration_ms: 0
}
const data = { enabled: true, keys: [{ id: 4, name: 'QA' }], mine: [], shared: [], cooldown: 30 }
function render(initial: 'svg' | 'fingerprint' = 'svg') {
  return mount(ModelCheckDialog, {
    props: { row, initial },
    global: {
      plugins: [
        createI18n({
          legacy: false,
          locale: 'zh',
          messages: {
            zh: { ...messages, common: { close: '关闭', cancel: '取消', refresh: '刷新', loading: '加载' } }
          }
        })
      ],
      stubs: {
        BaseDialog: { template: '<div><slot/><slot name="footer"/></div>' },
        Icon: true,
        ModelIcon: true,
        RouterLink: true
      }
    }
  })
}

describe('Model check dialog', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.resetAllMocks()
    api.admin = false
    api.history.mockResolvedValue(data)
  })
  afterEach(() => {
    vi.useRealTimers()
  })

  it('confirms removal of a personal check, refreshes history and clears its channel badge', async () => {
    const mine = { ...job, status: 'limited', kind: 'fingerprint' }
    api.history.mockResolvedValueOnce({ ...data, mine: [mine], shared: [{ ...mine, id: 'public' }] })
    const view = render('fingerprint')
    await flushPromises()
    await view.get('.record-delete').trigger('click')
    await view.get('.record-confirm .btn-secondary').trigger('click')
    expect(api.remove).not.toHaveBeenCalled()
    await view.get('.record-delete').trigger('click')
    const confirm = view.get('.record-confirm .btn-danger')
    await Promise.all([confirm.trigger('click'), confirm.trigger('click')])
    await flushPromises()
    expect(api.remove).toHaveBeenCalledOnce()
    expect(api.remove).toHaveBeenCalledWith({ model: row.model, group_id: 6, kind: 'fingerprint' }, 'one', 'mine')
    expect(view.emitted('completed')?.[0][0]).toMatchObject({ status: 'untested' })
    expect(view.find('.record-row').exists()).toBe(false)
    expect(api.run).not.toHaveBeenCalled()
    expect(api.quote).not.toHaveBeenCalled()
    view.unmount()
  })

  it('only offers public moderation to an administrator and keeps their own history separate', async () => {
    const shared = { ...job, id: 'pub', status: 'ready', svg: '<svg/>' }
    api.history.mockResolvedValue({ ...data, shared: [shared] })
    const viewer = render()
    await flushPromises()
    expect(viewer.find('.record-delete').exists()).toBe(false)
    viewer.unmount()
    api.admin = true
    const admin = render()
    await flushPromises()
    await admin.get('.record-delete').trigger('click')
    expect(admin.get('.record-confirm').text()).toContain('仅从公开列表撤下')
    api.history.mockResolvedValueOnce({ ...data, mine: [shared] })
    await admin.get('.record-confirm .btn-danger').trigger('click')
    await flushPromises()
    expect(api.remove).toHaveBeenCalledWith({ model: row.model, group_id: 6, kind: 'svg' }, 'pub', 'shared')
    expect(admin.find('img.art').exists()).toBe(false)
    expect(admin.emitted('completed')).toBeUndefined()
    expect(admin.get('.history [aria-pressed="true"]').text()).toBe('公开作品')
    admin.unmount()
  })

  it('shows a specific preview issue and keeps the report if deletion fails', async () => {
    api.history.mockResolvedValue({ ...data, mine: [{ ...job, status: 'incomplete', reason: 'previewBlocked', samples: [{ preview_issue: 'svgTiming' }] }] })
    api.remove.mockRejectedValueOnce(new Error('failed'))
    const view = render()
    await flushPromises()
    expect(view.text()).toContain('时间格式')
    await view.get('.record-delete').trigger('click')
    await view.get('.record-confirm .btn-danger').trigger('click')
    await flushPromises()
    expect(view.find('[role="alert"]').exists()).toBe(true)
    expect(view.find('.record-open').exists()).toBe(true)
    expect(api.run).not.toHaveBeenCalled()
    view.unmount()
  })

  it('opens public animations by default and replays locally even without a billing key', async () => {
    api.history.mockResolvedValue({
      ...data,
      enabled: false,
      keys: [],
      mine: [{ ...job, status: 'incomplete', reason: 'tooLarge' }],
      shared: [{ ...job, id: 'public', status: 'ready', svg: '<svg/>' }]
    })
    const dialog = render()
    await flushPromises()
    expect(dialog.get('.history [aria-pressed="true"]').text()).toBe('公开作品')
    await dialog.get('[data-testid="check-replay"]').trigger('click')
    expect(dialog.get('img.art').attributes('src')).toContain('data:image/svg+xml')
    expect(dialog.find('.receipt').exists()).toBe(false)
    await dialog.get('.history button').trigger('click')
    expect(dialog.find('img.art').exists()).toBe(false)
    expect(api.history).toHaveBeenCalledTimes(1)
    expect(api.quote).not.toHaveBeenCalled()
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it.each(['outputLimitEmpty', 'outputLimit', 'truncated'])('prioritizes animation after %s without resubmitting', async (reason) => {
    api.history.mockResolvedValue({ ...data, can_prioritize_output: true, mine: [{ ...job, status: 'incomplete', reason }] })
    const dialog = render()
    await flushPromises()
    expect(dialog.text()).not.toContain('可勾选')
    if (reason !== 'truncated') expect(dialog.text()).toContain('输出上限')
    const priority = dialog.get<HTMLInputElement>('[data-testid="check-prioritize-output"]')
    expect(priority.element.checked).toBe(true)
    await priority.setValue(false)
    expect(dialog.text()).toContain('重新检测会单独计费')
    expect(api.quote).not.toHaveBeenCalled()
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('replays a failed browser load locally without charging again', async () => {
    api.history.mockResolvedValue({ ...data, mine: [{ ...job, status: 'ready', svg: '<svg/>' }] })
    const dialog = render()
    await flushPromises()
    await dialog.get('img.art').trigger('error')
    expect(dialog.text()).toContain('可免费重播')
    await dialog.get('[data-testid="check-replay"]').trigger('click')
    expect(dialog.find('img.art').exists()).toBe(true)
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('uses a translated failure message when the server sends a newer preview issue', async () => {
    api.history.mockResolvedValue({ ...data, mine: [{
      ...job, status: 'incomplete', reason: 'outputLimitEmpty', samples: [{ preview_issue: 'newIssue' }]
    }] })
    const dialog = render()
    await flushPromises()
    expect(dialog.text()).toContain('已达到输出上限')
    expect(dialog.text()).not.toContain('channelMonitorV2.checks.')
    dialog.unmount()
  })

  it.each([true, false])('uses the same animation priority (%s) for the quote and confirmed request', async (enabled) => {
    api.history.mockResolvedValue({ ...data, can_prioritize_output: true })
    api.quote.mockResolvedValue({ id: 'ticket', estimate: 0.1, balance: 3 })
    api.run.mockResolvedValue(job)
    const dialog = render()
    await flushPromises()
    const target = { model: row.model, group_id: 6, kind: 'svg' }
    await dialog.get('[data-testid="check-estimate"]').trigger('click')
    await flushPromises()
    const preferred = { ...target, prioritize_output: true }
    expect(api.quote).toHaveBeenCalledWith(preferred, 4)
    if (!enabled) {
      await dialog.get('[data-testid="check-prioritize-output"]').setValue(false)
      expect(dialog.find('[data-testid="check-confirm"]').exists()).toBe(false)
      await dialog.get('[data-testid="check-estimate"]').trigger('click')
      await flushPromises()
      expect(api.quote).toHaveBeenLastCalledWith(target, 4)
    }
    expect(api.run).not.toHaveBeenCalled()
    await dialog.get('[data-testid="check-confirm"]').trigger('click')
    await flushPromises()
    expect(api.run).toHaveBeenCalledTimes(1)
    expect(api.run).toHaveBeenCalledWith(enabled ? preferred : target, 4, 'ticket')
    dialog.unmount()
  })

  it('keeps a manual opt-out across tabs and deletion only for the current model', async () => {
    const supported = { ...data, can_prioritize_output: true }
    api.history.mockResolvedValue(supported)
    const dialog = render()
    const priority = '[data-testid="check-prioritize-output"]'
    await flushPromises()
    await dialog.get(priority).setValue(false)
    await dialog.get('.check-tabs button:first-child').trigger('click')
    await flushPromises()
    expect(dialog.find(priority).exists()).toBe(false)
    api.history.mockResolvedValueOnce({ ...supported, mine: [{ ...job, status: 'incomplete' }] })
    await dialog.get('.check-tabs button:nth-child(2)').trigger('click')
    await flushPromises()
    expect(dialog.get<HTMLInputElement>(priority).element.checked).toBe(false)
    await dialog.get('.record-delete').trigger('click')
    await dialog.get('.record-confirm .btn-danger').trigger('click')
    await flushPromises()
    expect(api.remove).toHaveBeenCalledOnce()
    expect(dialog.get<HTMLInputElement>(priority).element.checked).toBe(false)
    await dialog.setProps({ row: { ...row, model: 'another' } })
    await flushPromises()
    expect(dialog.get<HTMLInputElement>(priority).element.checked).toBe(true)
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('invalidates the quote when changing keys through the shared selector', async () => {
    api.history.mockResolvedValue({ ...data, keys: [...data.keys, { id: 8, name: 'QA2' }] })
    api.quote.mockResolvedValue({ id: 'ticket', estimate: 0.1, balance: 3 })
    const dialog = render()
    await flushPromises()
    await dialog.get('[data-testid="check-estimate"]').trigger('click')
    await flushPromises()
    expect(dialog.find('[data-testid="check-confirm"]').exists()).toBe(true)
    await dialog.get('.select-trigger').trigger('click')
    await flushPromises()
    const option = document.querySelectorAll<HTMLElement>('.select-dropdown-portal [role="option"]')[1]
    option.click()
    await flushPromises()
    expect(dialog.find('[data-testid="check-confirm"]').exists()).toBe(false)
    await dialog.get('[data-testid="check-estimate"]').trigger('click')
    expect(dialog.find('[data-testid="check-prioritize-output"]').exists()).toBe(false)
    expect(api.quote).toHaveBeenLastCalledWith({ model: row.model, group_id: 6, kind: 'svg' }, 8)
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('shows only the quoted amount for fingerprint checks and hides effort on shared reports', async () => {
    api.history.mockResolvedValue({
      ...data,
      can_prioritize_output: true,
      shared: [{ ...job, kind: 'fingerprint', status: 'limited', requested_effort: 'max' }]
    })
    api.quote.mockResolvedValue({
      id: 'quote', requests: 3, estimate: 0.00496, balance: 25.4, effort: 'max',
      input_tokens: 448, output_tokens: 4096
    })
    const dialog = render('fingerprint')
    await flushPromises()
    await dialog.get('[data-testid="check-estimate"]').trigger('click')
    await flushPromises()
    expect(dialog.get('[data-testid="check-quote"]').text()).toBe('预估扣费 $0.00496')
    expect(api.quote).toHaveBeenCalledWith({ model: row.model, group_id: 6, kind: 'fingerprint' }, 4)
    expect(dialog.text()).not.toMatch(/思考强度|max|4096|25\.4|最多 3 次请求/)
    expect(dialog.text()).toContain('确认扣费并检测')
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('confirms once, restores an ongoing check and never resubmits on poll, reconnect or replay', async () => {
    api.quote.mockResolvedValue({
      id: 'ticket',
      estimate: 0.125,
      balance: 3,
      input_tokens: 128,
      output_tokens: 32000,
      requests: 1,
      effort: 'max'
    })
    api.run.mockResolvedValue(job)
    const first = render()
    await flushPromises()
    await first.get('[data-testid="check-estimate"]').trigger('click')
    await flushPromises()
    expect(first.get('[data-testid="check-quote"]').text()).toBe('预估扣费 $0.125')
    expect(first.text()).not.toMatch(/思考强度|max|32000|最多 1 次请求/)
    expect(first.text()).toContain('按实际用量')
    expect(first.text()).toContain('匿名公开')
    expect(api.run).not.toHaveBeenCalled()
    await first.get('[data-testid="check-confirm"]').trigger('click')
    await flushPromises()
    expect(first.text()).toContain('后台运行')
    first.unmount()
    api.history.mockResolvedValue({ ...data, pending: job })
    api.job
      .mockRejectedValueOnce({ status: 502 })
      .mockResolvedValueOnce(job)
      .mockResolvedValueOnce({
        ...job,
        status: 'ready',
        requested_effort: 'max',
        svg: '<svg/>',
        samples: [{ charges: [{ state: 'settled', cost: 0.125, input_tokens: 128, output_tokens: 900, effort: 'max' }] }]
      })
    const reopened = render()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1500)
    expect(reopened.text()).toContain('重新连接')
    await vi.advanceTimersByTimeAsync(9000)
    expect(reopened.text()).toContain('$0.125')
    expect(reopened.get('.receipt').text()).toContain('128 / 900 Token')
    expect(reopened.text()).not.toMatch(/思考强度|max/)
    await reopened.get('[data-testid="check-replay"]').trigger('click')
    expect(api.run).toHaveBeenCalledTimes(1)
    expect(api.job).toHaveBeenCalledTimes(3)
    reopened.unmount()
  })

  it('keeps polling through animation settlement without starting another paid request', async () => {
    api.history.mockResolvedValue({ ...data, pending: { ...job, at: new Date(Date.now() - 899000).toISOString() } })
    api.job.mockResolvedValueOnce({ ...job, status: 'ready', svg: '<svg/>' })
    const dialog = render()
    await flushPromises()
    expect(dialog.text()).toContain('15 分钟')
    await vi.advanceTimersByTimeAsync(1000)
    expect(dialog.text()).toContain('核对最终响应')
    await vi.advanceTimersByTimeAsync(2000)
    expect(dialog.find('img.art').exists()).toBe(true)
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('distinguishes a previously billed timeout from an unbilled animation', async () => {
    const sample = { charges: [{ state: 'settled', cost: 0.307080704, input_tokens: 3705, output_tokens: 23882 }] }
    const record = { ...job, status: 'incomplete', reason: 'timedOut', samples: [sample] }
    api.history.mockResolvedValue({ ...data, mine: [record] })
    const dialog = render()
    await flushPromises()
    expect(dialog.text()).toContain('未保存可重播动画')
    expect(dialog.text()).toContain('$0.307080704')
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('shows two consistent samples without claiming a third reply or an identity match', async () => {
    const record: CheckReport = {
      ...job, kind: 'fingerprint', status: 'samplePassed', attempts: 3, valid: 2,
      behavior: { family: 'claude', samples: 2, pairs: 0, total: 36, unanimous: 0, status: 'behaviorIncomplete' },
      identity: { native_samples: 0, native_agreement: 0, shape_agreement: 2, reason: 'insufficientSamples' },
      evidence: ['identity', 'family', 'blind', 'echo', 'feature'].map(dimension => ({
        dimension, verdict: ['identity', 'feature'].includes(dimension) ? 'unknown' : 'pass'
      })),
      samples: Array.from({ length: 3 }, (_, i) => ({
        valid: i !== 0, echo: row.model, family: 'claude', protocol: 'Messages', format: i !== 0,
        ...(i === 0 ? { reason: 'truncated' } : { blind: ['pass', 'pass', 'pass', 'pass'] })
      }))
    }
    api.history.mockResolvedValue({ ...data, mine: [record] })
    const view = render('fingerprint')
    await flushPromises()
    expect(view.get('[data-result="samplePassed"]').text()).toBe('特征一致')
    expect(view.get('.summary').text()).toContain('2 / 3')
    expect(view.get('.run-summary').text()).toContain('尚未独立核验型号身份')
    expect(view.get('[data-verdict="reference"]').text()).toContain('8 / 8')
    expect(view.get('[data-verdict="reference"]').text()).toContain('4 题未作答')
    expect(view.get('.response-lines').text()).toContain('模型输出提前结束')
    expect(view.find('.pair-score').exists()).toBe(false)
    expect(api.run).not.toHaveBeenCalled()
    view.unmount()
  })

  it('distinguishes stable answers from verified identity in a saved report without rerunning it', async () => {
    const record: CheckReport = {
      ...job, kind: 'fingerprint', status: 'consistencyPassed', attempts: 3, valid: 3,
      behavior: { samples: 3, pairs: 30, total: 36, unanimous: 9, status: 'behaviorCollected' },
      identity: { native_samples: 0, native_agreement: 0, shape_agreement: 3, reason: 'missingFingerprint' },
      evidence: ['identity', 'family', 'blind', 'echo', 'feature'].map((dimension) => ({
        dimension, verdict: dimension === 'identity' ? 'unknown' : dimension === 'blind' ? 'miss' : 'pass'
      })),
      samples: Array.from({ length: 3 }, (_, i) => ({
        valid: true, echo: row.model, family: 'gpt', protocol: 'Responses', format: true,
        blind: ['pass', 'pass', i === 1 ? 'miss' : 'pass', 'pass']
      }))
    }
    api.history.mockResolvedValue({ ...data, mine: [record], shared: [{ ...record, id: 'public' }] })
    const view = render('fingerprint')
    await flushPromises()
    expect(view.get('[data-result="consistencyPassed"]').text()).toBe('特征一致')
    expect(view.get('.summary').text()).toContain('100%')
    expect(view.get('.run-summary').text()).toContain('尚未独立核验型号身份')
    expect(view.get('.signals [data-verdict="unknown"] header').text()).toContain('行为稳定')
    expect(view.get('.pair-score').text()).toContain('30 / 36')
    expect(view.get('.pair-score').text()).toContain('83.3%')
    expect(view.get('.echo strong').text()).toBe('100%')
    expect(view.get('[data-verdict="reference"]').text()).toContain('仅供参考')
    expect(view.get('[data-verdict="reference"]').text()).toContain('11 / 12')
    expect(view.findAll('.questions [data-result="miss"]')).toHaveLength(1)
    expect(view.text()).not.toContain('证据有限')
    expect(view.text()).not.toContain('5 / 5')
    expect(view.get('.record-list').text()).toContain('特征一致')
    await view.get('.history button[aria-pressed="false"]').trigger('click')
    expect(view.get('.run-summary').text()).toContain('尚未独立核验型号身份')
    expect(api.run).not.toHaveBeenCalled()
    expect(api.quote).not.toHaveBeenCalled()
    view.unmount()
  })

  it('renders every blind answer, keeps uncalibrated identity distinct and prevents stale tab writes', async () => {
    const sample = {
      valid: true,
      echo: 'gpt-test',
      family: 'gpt',
      protocol: 'Responses',
      format: true,
      blind: ['pass', 'pass', 'miss', 'pass']
    }
    const record = {
      ...job,
      kind: 'fingerprint',
      status: 'different',
      valid: 3,
      samples: [sample, sample, sample],
      evidence: ['identity', 'family', 'blind', 'echo', 'feature'].map((dimension) => ({
        dimension,
        verdict: dimension === 'identity' ? 'unknown' : 'pass'
      }))
    }
    api.history
      .mockResolvedValueOnce({ ...data, pending: job })
      .mockResolvedValueOnce({ ...data, shared: [record] })
    let resolve!: (result: CheckReport) => void
    api.job.mockImplementation(
      () =>
        new Promise((r) => {
          resolve = r
        })
    )
    const dialog = render()
    await flushPromises()
    await vi.advanceTimersByTimeAsync(1500)
    await dialog.get('.check-tabs button').trigger('click')
    await flushPromises()
    resolve({ ...job, status: 'ready', svg: '<svg/>' })
    await flushPromises()
    expect(dialog.findAll('.signals > div')).toHaveLength(5)
    expect(dialog.findAll('.questions [data-result]')).toHaveLength(12)
    expect(dialog.text()).toContain('未校准')
    expect(dialog.text()).toContain('9 / 12')
    expect(dialog.findAll('.echo code')).toHaveLength(1)
    expect(dialog.get('.echo').text()).toContain('3 / 3')
    expect(dialog.get('.echo strong').text()).toBe('100%')
    expect(dialog.find('.receipt').exists()).toBe(false)
    expect(dialog.find('img.art').exists()).toBe(false)
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })

  it('distinguishes a missing public answer from a parsed answer with a formatting difference', async () => {
    api.history.mockResolvedValue({
      ...data,
      shared: [
        {
          ...job,
          kind: 'fingerprint',
          status: 'limited',
          valid: 1,
          samples: [
            { valid: true, format: false },
            { valid: false, format: false }
          ],
          evidence: [{ dimension: 'feature', verdict: 'unknown' }]
        }
      ]
    })
    const dialog = render('fingerprint')
    await flushPromises()
    const rows = dialog.findAll('.response-lines .line')
    expect(rows[0].text()).toContain('已解析，格式有差异')
    expect(rows[1].text()).toContain('无法判断')
    expect(dialog.find('.receipt').exists()).toBe(false)
    dialog.unmount()
  })

  it('shows local processing failures and a confirmed waiver without loading the SVG', async () => {
    api.history.mockResolvedValue({
      ...data,
      mine: [
        {
          ...job,
          status: 'incomplete',
          reason: 'tooLarge',
          samples: [{ charges: [{ cost: 0, state: 'waived', input_tokens: 1, output_tokens: 2 }] }]
        }
      ]
    })
    const dialog = render()
    await flushPromises()
    expect(dialog.text()).toContain('超出预览容量')
    expect(dialog.text()).toContain('免扣余额')
    expect(dialog.find('img').exists()).toBe(false)
    dialog.unmount()
  })

  it.each([
    ['gpt-other', '66.7%', 'gpt-other × 1'],
    [undefined, '66.7%', '无有效回显 × 1']
  ])('shows declared share including a different or missing echo (%s)', async (echo, share, other) => {
    api.history.mockResolvedValue({
      ...data,
      shared: [{
        ...job, kind: 'fingerprint', status: 'limited', attempts: 3, valid: 3,
        samples: ['gpt-test', 'GPT-TEST', echo].map((model) => ({ echo: model, valid: true, format: true })),
        identity: { native_samples: 0, native_agreement: 0, shape_agreement: 3, reason: 'missingFingerprint' },
        evidence: [{ dimension: 'identity', verdict: 'unknown' }, { dimension: 'echo', verdict: 'miss' }]
      }]
    })
    const dialog = render('fingerprint')
    await flushPromises()
    expect(dialog.get('.echo code').text()).toBe('gpt-test')
    expect(dialog.get('.echo strong').text()).toBe(share)
    expect(dialog.get('.other-echoes').text()).toBe(other)
    expect(dialog.get('.identity-stats').text()).toContain('0 / 3')
    expect(dialog.get('.identity-stats').text()).toContain('3 / 3')
    expect(dialog.text()).toContain('响应未提供可用的原生指纹')
    expect(api.run).not.toHaveBeenCalled()
    dialog.unmount()
  })
})

describe('Behavior evidence', () => {
  const report: CheckReport = {
    ...job, kind: 'fingerprint', status: 'limited', valid: 3, can_enroll: true,
    samples: Array.from({ length: 3 }, () => ({ valid: true, format: true })),
    evidence: [{ dimension: 'identity', verdict: 'unknown' }],
    behavior: { samples: 3, pairs: 34, total: 36, unanimous: 11, status: 'behaviorCollected' }
  }
  function panel(item: CheckReport, admin = false) {
    return mount(CheckEvidencePanel, {
      props: { report: item, admin },
      global: { plugins: [createI18n({
        legacy: false, locale: 'zh',
        messages: { zh: { ...messages, common: { cancel: '取消', loading: '加载' } } }
      })] }
    })
  }

  it.each([
    ['corePassed', 23, 6, 'behaviorUnstable', '63.9%', '不足 24 对'],
    ['consistencyPassed', 27, 8, 'behaviorCollected', '75%', '型号回显、回答结构与行为表现一致']
  ] as const)('reports DeepSeek checks separately from identity (%s)', (status, pairs, unanimous, state, percent, message) => {
    const model = 'deepseek-v4.1-flash-1214'
    const view = panel({
      ...report, model, status, attempts: 3, can_enroll: false,
      samples: Array.from({ length: 3 }, () => ({ valid: true, format: true, echo: model, family: 'deepseek' })),
      evidence: ['identity', 'family', 'blind', 'echo', 'feature'].map((dimension) => ({
        dimension, verdict: dimension === 'identity' ? 'unknown' : 'pass'
      })),
      identity: { native_samples: 0, native_agreement: 0, shape_agreement: 3, reason: 'missingFingerprint' },
      behavior: { ...report.behavior!, family: 'deepseek', pairs, unanimous, status: state,
        candidates: [{ model: 'gpt-6.3-astra', family: 'gpt', hits: 24, stability: 32 }] }
    })
    expect(view.get('.scope').text()).toContain('DeepSeek')
    expect(view.get('.scope').text()).toContain('暂无可用的型号基准')
    expect(view.get('.summary').text()).toContain('100%')
    expect(view.get('.run-summary').text()).toContain(message)
    expect(view.get('.signals header').text()).toContain(status === 'corePassed' ? '待核验' : '行为稳定')
    expect(view.get('.pair-score').text()).toContain(percent)
    expect(view.get('.echo strong').text()).toBe('100%')
    expect(view.text()).not.toContain('gpt-6.3-astra')
    expect(view.find('.match-row').exists()).toBe(false)
    view.unmount()
  })

  it('keeps only same-family candidates in both ranking and score details', () => {
    const view = panel({
      ...report, model: 'claude-sonnet-5-6', behavior: {
        ...report.behavior!, family: 'claude', has_reference: true, status: 'behaviorClosest',
        candidates: [
          { model: 'gpt-6.3-astra', family: 'gpt', hits: 36, stability: 36 },
          { model: 'claude-sonnet-5-6', family: 'claude', hits: 35, stability: 35 },
          { model: 'claude-opus-5-6', family: 'claude', hits: 29, stability: 33 }
        ]
      }
    })
    expect(view.get('.scope').text()).toContain('Claude')
    expect(view.findAll('.match-row')).toHaveLength(2)
    expect(view.get('.leading').text()).toContain('claude-sonnet-5-6')
    expect(view.text()).not.toContain('gpt-6.3-astra')
    view.unmount()
  })

  it('shows stability without a reference, never a fictitious match or a public enrollment control', () => {
    const view = panel(report)
    expect(view.get('.behavior').text()).toContain('94.4%')
    expect(view.text()).toContain('暂无可用的型号基准')
    expect(view.find('.match-row').exists()).toBe(false)
    expect(view.find('.enroll').exists()).toBe(false)
    view.unmount()
  })

  it('shows measured overlap and keeps ambiguous comparisons inconclusive', () => {
    const view = panel({
      ...report, can_enroll: false,
      behavior: {
        ...report.behavior!, status: 'behaviorTie',
        candidates: ['gpt-a', 'gpt-b', 'gpt-c'].map((model, i) => ({ model, family: 'gpt', hits: 35 - i, stability: 32 }))
      }
    })
    const rows = view.findAll('.match-row')
    expect(rows).toHaveLength(3)
    expect(rows[0].text()).toContain('gpt-a')
    expect(rows[0].text()).toContain('97.2%')
    expect(view.find('.leading').exists()).toBe(false)
    expect(view.text()).toContain('暂时无法区分型号')
    view.unmount()
  })

  it('only stores an eligible private report after manual confirmation without running another check', async () => {
    vi.resetAllMocks()
    api.admin = false
    api.enroll.mockResolvedValue({})
    const view = panel(report, true)
    await view.get('.enroll button').trigger('click')
    await view.get('.enroll .btn-secondary').trigger('click')
    expect(api.enroll).not.toHaveBeenCalled()
    await view.get('.enroll button').trigger('click')
    const save = view.get('.enroll .btn-primary')
    await Promise.all([save.trigger('click'), save.trigger('click')])
    await flushPromises()
    expect(api.enroll).toHaveBeenCalledTimes(1)
    expect(api.enroll).toHaveBeenCalledWith(report)
    expect(view.text()).toContain('已存入基准库')
    expect(api.run).not.toHaveBeenCalled()
    expect(api.quote).not.toHaveBeenCalled()
    view.unmount()
  })
})
