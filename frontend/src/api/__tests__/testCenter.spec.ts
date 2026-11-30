import { describe, expect, it, vi } from 'vitest'
import {
  isTestChatModel, isTestImageModel, keyUnavailableReason, listTestModels,
  runChatTest, runImageTest, supportsTestImages,
} from '../testCenter'
import type { ApiKey, Group } from '@/types'

const key = { status: 'active', group_id: 1, group: { id: 1, status: 'active', platform: 'openai', allow_image_generation: true }, quota: 0, quota_used: 0 } as ApiKey
const opts = { apiKey: 'sk-selected-user-key', model: 'gpt-chat', messages: [{ role: 'user' as const, content: '你好' }] }
const delta = (content: string) => ({ choices: [{ index: 0, delta: { content }, finish_reason: null }] })
const end = (reason = 'stop') => ({ choices: [{ index: 0, delta: {}, finish_reason: reason }] })
const frame = (event: unknown) => `data: ${JSON.stringify(event)}\r\n\r\n`

function sse(text: string, close = true) {
  const bytes = new TextEncoder().encode(text)
  const cancel = vi.fn()
  const stream = new ReadableStream({
    start(controller) {
      // One byte per chunk exercises UTF-8 and every possible SSE boundary.
      for (const byte of bytes) controller.enqueue(new Uint8Array([byte]))
      if (close) controller.close()
    }, cancel,
  })
  return { response: new Response(stream, { headers: { 'content-type': 'text/event-stream', 'x-request-id': 'request-42' } }), cancel }
}

describe('user test center gateway client', () => {
  it('discovers only models returned for the selected API key, without session credentials', async () => {
    localStorage.setItem('auth_token', 'login-jwt-must-not-be-sent')
    const fetchImpl = vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: [{ id: 'z' }, { id: 'a' }, { id: 'z' }, {}] })))
    expect(await listTestModels({ ...opts, fetchImpl })).toEqual(['a', 'z'])
    expect(fetchImpl).toHaveBeenCalledWith(expect.stringMatching(/\/v1\/models$/), expect.objectContaining({
      method: 'GET', credentials: 'omit', redirect: 'error', cache: 'no-store',
      headers: { Authorization: 'Bearer sk-selected-user-key', 'Content-Type': 'application/json' },
    }))
    expect(JSON.stringify(fetchImpl.mock.calls)).not.toContain('login-jwt')
    expect(JSON.stringify(fetchImpl.mock.calls)).not.toContain('/admin/')
  })

  it('streams split UTF-8 text, preserves conversation, usage and a terminal result', async () => {
    const { response } = sse(': keepalive\r\n\r\n' + frame(delta('你好')) + frame(delta('！')) + frame(end()) + frame({ choices: [], usage: { prompt_tokens: 7, completion_tokens: 3 } }) + 'data: [DONE]\r\n\r\n')
    const fetchImpl = vi.fn().mockResolvedValue(response)
    const onContent = vi.fn()
    const result = await runChatTest({ ...opts, fetchImpl, onContent })
    expect(result).toMatchObject({ content: '你好！', finishReason: 'stop', requestId: 'request-42', usage: { inputTokens: 7, outputTokens: 3 } })
    expect(onContent.mock.calls).toEqual([['你好'], ['你好！']])
    const body = JSON.parse(fetchImpl.mock.calls[0][1].body)
    expect(body.messages).toEqual(opts.messages)
    expect(body.stream).toBe(true)
    expect(fetchImpl.mock.calls[0][0]).toMatch(/\/v1\/chat\/completions$/)
  })

  it('finishes on DONE without waiting for a permanently open stream', async () => {
    const { response, cancel } = sse(frame(delta('OK')) + frame(end()) + 'data: [DONE]\n\n', false)
    expect((await runChatTest({ ...opts, fetchImpl: vi.fn().mockResolvedValue(response) })).content).toBe('OK')
    expect(cancel).toHaveBeenCalled()
  })

  it.each([
    [frame(delta('partial')), 'incompleteStream'],
    [frame(delta('partial')) + frame(end()), 'incompleteStream'],
    [frame(delta('partial')) + 'data: [DONE]\n\n', 'incompleteStream'],
    [frame(end()) + 'data: [DONE]\n\n', 'emptyReply'],
    ['data: invalid json\n\n', 'invalidResponse'],
    [frame(end('content_filter')) + 'data: [DONE]\n\n', 'contentFiltered'],
  ])('does not report an incomplete or invalid response as success (%s)', async (text, code) => {
    await expect(runChatTest({ ...opts, fetchImpl: vi.fn().mockResolvedValue(sse(text).response) })).rejects.toMatchObject({ code, requestId: 'request-42' })
  })

  it('uses safe status and policy diagnoses for HTTP and in-stream errors', async () => {
    const fetchImpl = vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: { message: `Denied ${opts.apiKey}` } }), { status: 403 }))
    await expect(runChatTest({ ...opts, fetchImpl })).rejects.toMatchObject({ code: 'permissionDenied', diagnostics: { status: 403 } })
    const { response } = sse(frame(delta('partial')) + frame({ type: 'response.failed', response: {
      error: { reason: 'content_policy', code: 'content_policy_violation', message: `Denied ${opts.apiKey}` },
    } }))
    const onContent = vi.fn()
    await expect(runChatTest({ ...opts, onContent, fetchImpl: vi.fn().mockResolvedValue(response) })).rejects.toMatchObject({
      code: 'contentFiltered', message: 'contentFiltered', requestId: 'request-42',
      diagnostics: { reason: 'content_policy', gatewayCode: 'content_policy_violation', status: undefined },
    })
    expect(onContent).toHaveBeenLastCalledWith('partial')
  })

  it('reports insufficient account balance during model discovery', async () => {
    const response = new Response(JSON.stringify({ error: {
      type: 'billing_error', code: 'INSUFFICIENT_BALANCE', reason: 'INSUFFICIENT_BALANCE', message: '账户余额不足。',
    } }), { status: 403, headers: { 'x-client-request-id': 'balance-403', 'x-request-id': 'provider-request-id' } })
    await expect(listTestModels({ ...opts, fetchImpl: vi.fn().mockResolvedValue(response) })).rejects.toMatchObject({
      code: 'insufficientBalance', requestId: 'balance-403', retryable: false,
      diagnostics: { status: 403, reason: 'INSUFFICIENT_BALANCE' },
    })
  })

  it('uses only the projected gateway customization as customer-facing text', async () => {
    const response = new Response(JSON.stringify({ error: {
      reason: 'INSUFFICIENT_BALANCE', message_customized: true,
      message: '太阳新世界（codex.magicrealms.top）：请充值后继续使用。',
    } }), { status: 403 })
    await expect(listTestModels({ ...opts, fetchImpl: vi.fn().mockResolvedValue(response) })).rejects.toMatchObject({
      code: 'insufficientBalance', publicMessage: '请充值后继续使用。',
    })
    const unsafe = new Response(JSON.stringify({ error: {
      reason: 'INSUFFICIENT_BALANCE', message_customized: true, message: `key ${opts.apiKey}`,
    } }), { status: 403 })
    await expect(listTestModels({ ...opts, fetchImpl: vi.fn().mockResolvedValue(unsafe) })).rejects.toMatchObject({
      code: 'insufficientBalance', publicMessage: '',
    })
  })

  it('reports local billing exhaustion if the stream has already begun', async () => {
    const { response } = sse(frame({ error: { type: 'billing_error', message: 'insufficient balance' } }))
    await expect(runChatTest({ ...opts, fetchImpl: vi.fn().mockResolvedValue(response) })).rejects.toMatchObject({
      code: 'insufficientBalance', requestId: 'request-42',
    })
  })

  it('keeps an upstream balance error distinct from the selected key’s account balance', async () => {
    const response = new Response(JSON.stringify({ error: {
      code: 'INSUFFICIENT_BALANCE', message: 'Gateway request could not be completed',
    } }), { status: 403 })
    await expect(runImageTest({ ...opts, prompt: 'cat', fetchImpl: vi.fn().mockResolvedValue(response) })).rejects.toMatchObject({
      code: 'permissionDenied', message: 'permissionDenied',
    })
  })

  it.each([
    [400, 'invalid_json', 'invalidJSON'],
    [502, 'first_output_timeout', 'firstOutputTimeout'],
    [503, 'no_available_route', 'noAvailableRoute'],
    [503, 'model_pricing_unavailable', 'pricingUnavailable'],
    [429, 'gateway_queue_full', 'queueFull'],
  ])('maps HTTP %s with reason %s', async (status, reason, code) => {
    const response = new Response(JSON.stringify({ error: { reason, message: 'diagnostics' } }), {
      status, headers: { 'retry-after': '7', 'x-client-request-id': 'trace-7' },
    })
    await expect(listTestModels({ ...opts, fetchImpl: vi.fn().mockResolvedValue(response) })).rejects.toMatchObject({
      code, diagnostics: { status, reason, retryAfter: 7, requestId: 'trace-7' },
    })
  })

  it('distinguishes opaque gateway failures from browser network failures', async () => {
    const opaque = new Response('<html>private service unavailable</html>', { status: 503, headers: { 'x-request-id': opts.apiKey } })
    await expect(listTestModels({ ...opts, fetchImpl: vi.fn().mockResolvedValue(opaque) })).rejects.toMatchObject({
      code: 'serviceUnavailable', requestId: '', diagnostics: { status: 503 },
    })
    await expect(listTestModels({ ...opts, fetchImpl: vi.fn().mockRejectedValue(new TypeError('network down')) })).rejects.toMatchObject({
      code: 'networkError', diagnostics: {},
    })
  })

  it('does not accept a JSON body with HTTP 200 as a completed stream', async () => {
    await expect(runChatTest({ ...opts, fetchImpl: vi.fn().mockResolvedValue(new Response('{}', { headers: { 'content-type': 'application/json' } })) })).rejects.toMatchObject({ code: 'invalidResponse' })
  })

  it('distinguishes output length limits and user cancellation', async () => {
    expect((await runChatTest({ ...opts, fetchImpl: vi.fn().mockResolvedValue(sse(frame(delta('limited')) + frame(end('length')) + 'data: [DONE]\n\n').response) })).finishReason).toBe('length')
    const controller = new AbortController()
    await expect(runChatTest({ ...opts, signal: controller.signal, onContent: () => controller.abort(), fetchImpl: vi.fn().mockResolvedValue(sse(frame(delta('partial')) + frame(end()) + 'data: [DONE]\n\n').response) })).rejects.toMatchObject({ name: 'AbortError' })
  })

  it('generates one image using the selected key through the billed gateway', async () => {
    const fetchImpl = vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: [{ b64_json: 'aGVsbG8=', revised_prompt: 'A cat' }] }), { headers: { 'x-request-id': 'image-7' } }))
    const result = await runImageTest({ ...opts, model: 'gpt-image-2', prompt: 'cat', fetchImpl })
    expect(result.images).toEqual([{ src: 'data:image/png;base64,aGVsbG8=', revisedPrompt: 'A cat' }])
    expect(result.requestId).toBe('image-7')
    expect(fetchImpl).toHaveBeenCalledWith(expect.stringMatching(/\/v1\/images\/generations$/), expect.objectContaining({
      headers: { Authorization: 'Bearer sk-selected-user-key', 'Content-Type': 'application/json' },
      body: JSON.stringify({ model: 'gpt-image-2', prompt: 'cat', n: 1, response_format: 'b64_json' }),
    }))
  })

  it.each(['javascript:alert(1)', 'data:text/html;base64,YQ==', 'data:image/svg+xml;base64,YQ==', 'https://user:password@example.com/image.png', '//example.com/image.png'])('rejects unsafe image links (%s)', async url => {
    await expect(runImageTest({ ...opts, prompt: 'cat', fetchImpl: vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: [{ url }] }))) })).rejects.toMatchObject({ code: 'emptyImage' })
  })

  it('accepts safe image URLs and surfaces image permission errors', async () => {
    const fetchImpl = vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: [{ url: 'https://example.com/cat.png' }] })))
    expect((await runImageTest({ ...opts, prompt: 'cat', fetchImpl })).images[0].src).toBe('https://example.com/cat.png')
    await expect(runImageTest({ ...opts, prompt: 'cat', fetchImpl: vi.fn().mockResolvedValue(new Response(JSON.stringify({
      error: { reason: 'image_generation_not_allowed', message: 'Image generation disabled' },
    }), { status: 403 })) })).rejects.toMatchObject({ code: 'imageNotAllowed', diagnostics: { status: 403 } })
  })
})

describe('key availability and model capabilities', () => {
  it('excludes inactive, expired, exhausted and unavailable-group keys', () => {
    expect(keyUnavailableReason(key)).toBeNull()
    expect(keyUnavailableReason({ ...key, status: 'inactive' })).toBe('keyInactive')
    expect(keyUnavailableReason({ ...key, expires_at: '2000-01-01T00:00:00Z' })).toBe('keyExpired')
    expect(keyUnavailableReason({ ...key, quota: 10, quota_used: 10 })).toBe('keyQuotaExhausted')
    expect(keyUnavailableReason({ ...key, group_id: null })).toBe('keyGroupUnavailable')
    expect(keyUnavailableReason({ ...key, group: { ...key.group!, status: 'inactive' } })).toBe('keyGroupUnavailable')
  })

  it('accepts image permission on a later selected group, but never on unrelated or disabled groups', () => {
    const text = { ...key.group!, allow_image_generation: false }
    const image = { ...key.group!, id: 2 }
    const routed = { ...key, group: text, group_ids: [1, 2] }
    expect(supportsTestImages(routed, [text, image])).toBe(true)
    expect(supportsTestImages({ ...routed, group_ids: [1] }, [text, image])).toBe(false)
    expect(supportsTestImages(routed, [text, { ...image, status: 'inactive' } as Group])).toBe(false)
    expect(keyUnavailableReason({ ...routed, group: { ...text, status: 'inactive' } }, Date.now(), [image])).toBeNull()
  })

  it('enforces image permission in addition to protocol capability', () => {
    expect(supportsTestImages(key)).toBe(true)
    expect(supportsTestImages({ ...key, group: { ...key.group!, allow_image_generation: false } })).toBe(false)
    expect(supportsTestImages({ ...key, group: { ...key.group!, platform: 'gemini' } })).toBe(false)
    for (const model of ['gpt-image-2', 'grok-imagine-image', 'gemini-3-pro-image-preview']) {
      expect(isTestImageModel(model)).toBe(true)
      expect(isTestChatModel(model)).toBe(false)
    }
    for (const model of ['grok-imagine-video', 'grok-imagine-edit', 'text-embedding-3-small', 'whisper-1']) expect(isTestChatModel(model)).toBe(false)
    expect(isTestChatModel('gpt-6.1-sol')).toBe(true)
    expect(isTestChatModel('claude-sonnet-4-6')).toBe(true)
  })
})
