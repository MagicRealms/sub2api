import { buildGatewayUrl } from './url'
import { responseDiagnostics, testGatewayError, TestCenterError } from './testCenterErrors'
import type { ApiKey, Group } from '@/types'

export { TestCenterError } from './testCenterErrors'

export interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
}

export interface TestUsage {
  inputTokens: number
  outputTokens: number
}

export interface ChatTestResult {
  content: string
  finishReason: string
  durationMs: number
  firstTokenMs?: number
  requestId: string
  usage?: TestUsage
}

export interface ImageTestResult {
  images: Array<{ src: string; revisedPrompt?: string }>
  durationMs: number
  requestId: string
}

type RequestOptions = { apiKey: string; signal?: AbortSignal; fetchImpl?: typeof fetch }

async function gatewayFetch(path: string, options: RequestOptions, body?: unknown): Promise<Response> {
  // Deliberately bypass the dashboard Axios client: gateway requests authenticate
  // with the selected user's API key, never the login JWT or an administrator key.
  try {
    return await (options.fetchImpl ?? fetch)(buildGatewayUrl(path), {
      method: body === undefined ? 'GET' : 'POST',
      headers: { Authorization: `Bearer ${options.apiKey}`, 'Content-Type': 'application/json' },
      credentials: 'omit',
      redirect: 'error',
      cache: 'no-store',
      referrerPolicy: 'no-referrer',
      signal: options.signal,
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    })
  } catch (error) {
    if (options.signal?.aborted) throw error
    throw new TestCenterError('networkError')
  }
}

async function readJSON(response: Response, options: RequestOptions): Promise<Record<string, any>> {
  const diagnostics = responseDiagnostics(response, options.apiKey)
  let payload: Record<string, any>
  try {
    payload = await response.json()
  } catch (error) {
    if (options.signal?.aborted) throw error
    if (!response.ok) throw testGatewayError(null, options.apiKey, diagnostics)
    throw new TestCenterError('invalidResponse', diagnostics)
  }
  if (!response.ok || payload?.error || payload?.response?.error) {
    throw testGatewayError(payload, options.apiKey, diagnostics)
  }
  if (!payload || typeof payload !== 'object') throw new TestCenterError('invalidResponse', diagnostics)
  return payload
}

export async function listTestModels(options: RequestOptions): Promise<string[]> {
  const response = await gatewayFetch('/v1/models', options)
  const payload = await readJSON(response, options)
  if (!Array.isArray(payload.data)) throw new TestCenterError('invalidResponse', responseDiagnostics(response, options.apiKey))
  return [...new Set<string>(payload.data.flatMap((item: { id?: unknown }) => typeof item?.id === 'string' && item.id.trim() ? [item.id] : []))].sort()
}

function selectedKeyGroups(key: ApiKey, groups: readonly Group[]): Group[] {
  const ids = key.group_ids?.length ? key.group_ids : key.group_id ? [key.group_id] : []
  return ids.flatMap(id => {
    const group = groups.find(group => group.id === id) ?? (key.group?.id === id ? key.group : undefined)
    return group ? [group] : []
  })
}

export function keyUnavailableReason(key: ApiKey, now = Date.now(), groups: readonly Group[] = []): string | null {
  if (key.status !== 'active') return key.status === 'expired' ? 'keyExpired' : key.status === 'quota_exhausted' ? 'keyQuotaExhausted' : 'keyInactive'
  if (key.expires_at && Date.parse(key.expires_at) <= now) return 'keyExpired'
  if (key.quota > 0 && key.quota_used >= key.quota) return 'keyQuotaExhausted'
  if (!selectedKeyGroups(key, groups).some(group => group.status === 'active')) return 'keyGroupUnavailable'
  return null
}

export function isTestImageModel(model: string): boolean {
  return /^(gpt-image-|dall-e-)/i.test(model) || /^grok-imagine(?:-image.*)?$/i.test(model) || /^gemini-.*image/i.test(model)
}

export function isTestChatModel(model: string): boolean {
  return !isTestImageModel(model) && !/(?:embed|whisper|\btts\b|\baudio\b|realtime|moderation|transcri|\bvideo\b|^sora|grok-imagine)/i.test(model)
}

export function supportsTestImages(key: ApiKey, groups: readonly Group[] = []): boolean {
  return selectedKeyGroups(key, groups).some(group => group.status === 'active' && group.allow_image_generation === true && ['openai', 'grok', 'composite'].includes(group.platform))
}

/** Consume complete SSE frames, including split UTF-8, CRLF and multiline data. */
export async function runChatTest(options: RequestOptions & {
  model: string
  messages: ChatMessage[]
  onContent?: (content: string) => void
}): Promise<ChatTestResult> {
  const started = performance.now()
  const response = await gatewayFetch('/v1/chat/completions', options, {
    model: options.model,
    messages: options.messages,
    stream: true,
    stream_options: { include_usage: true },
    max_tokens: 2048,
  })
  const diagnostics = responseDiagnostics(response, options.apiKey)
  if (!response.ok) await readJSON(response, options)
  if (!response.headers.get('content-type')?.includes('text/event-stream')) {
    // Some gateways return a JSON error with HTTP 200.
    await readJSON(response, options)
    throw new TestCenterError('invalidResponse', diagnostics)
  }
  const reader = response.body?.getReader()
  if (!reader) throw new TestCenterError('invalidResponse', diagnostics)
  let content = ''
  let finishReason = ''
  let firstTokenMs: number | undefined
  let usage: TestUsage | undefined
  let finished = false
  let buffer = ''
  let data: string[] = []
  const decoder = new TextDecoder()

  function frame() {
    const raw = data.join('\n').trim()
    data = []
    if (!raw) return
    if (raw === '[DONE]') { finished = true; return }
    let event: Record<string, any>
    try { event = JSON.parse(raw) } catch { throw new TestCenterError('invalidResponse', diagnostics) }
    if (!event || typeof event !== 'object') throw new TestCenterError('invalidResponse', diagnostics)
    if (event.error || event.response?.error || event.type === 'error' || event.type === 'response.failed') {
      throw testGatewayError(event, options.apiKey, diagnostics)
    }
    const choice = event.choices?.find((item: { index?: number }) => item.index === 0) ?? event.choices?.[0]
    const delta = choice?.delta?.content ?? choice?.delta?.refusal
    if (typeof delta === 'string' && delta) {
      firstTokenMs ??= Math.round(performance.now() - started)
      content += delta
      options.onContent?.(content)
    }
    if (typeof choice?.finish_reason === 'string') finishReason = choice.finish_reason
    if (event.usage) usage = { inputTokens: event.usage.prompt_tokens ?? 0, outputTokens: event.usage.completion_tokens ?? 0 }
  }

  function consume(text: string) {
    buffer += text
    let newline: number
    while (!finished && (newline = buffer.indexOf('\n')) >= 0) {
      const line = buffer.slice(0, newline).replace(/\r$/, '')
      buffer = buffer.slice(newline + 1)
      if (!line) frame()
      else if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''))
    }
  }

  try {
    while (!finished) {
      const { done, value } = await reader.read()
      if (done) {
        consume(decoder.decode() + '\n\n')
        break
      }
      consume(decoder.decode(value, { stream: true }))
    }
    if (options.signal?.aborted) throw new DOMException('Aborted', 'AbortError')
    if (finishReason === 'content_filter') throw new TestCenterError('contentFiltered', diagnostics)
    if (!finished || !finishReason) throw new TestCenterError('incompleteStream', diagnostics)
    if (!content.trim()) throw new TestCenterError('emptyReply', diagnostics)
    return { content, finishReason, durationMs: Math.round(performance.now() - started), firstTokenMs, requestId: diagnostics.requestId ?? '', usage }
  } catch (error) {
    if (error instanceof TestCenterError || options.signal?.aborted) throw error
    throw new TestCenterError('incompleteStream', diagnostics)
  } finally {
    // A valid terminal frame completes the request even if the upstream keeps its
    // connection open. Never replay a failed, partial or cancelled generation.
    await reader.cancel().catch(() => {})
    reader.releaseLock()
  }
}

function imageSource(item: Record<string, unknown>): string {
  if (typeof item.b64_json === 'string' && /^[a-z\d+/=\r\n]+$/i.test(item.b64_json)) {
    const mime = item.b64_json.startsWith('/9j/') ? 'image/jpeg' : item.b64_json.startsWith('UklGR') ? 'image/webp' : 'image/png'
    return `data:${mime};base64,${item.b64_json}`
  }
  if (typeof item.url !== 'string') return ''
  if (/^data:image\/(?:png|jpeg|webp|gif|avif);base64,[a-z\d+/=\r\n]+$/i.test(item.url)) return item.url
  try {
    const url = new URL(item.url)
    return ['https:', 'http:'].includes(url.protocol) && !url.username && !url.password ? url.href : ''
  } catch { return '' }
}

export async function runImageTest(options: RequestOptions & { model: string; prompt: string }): Promise<ImageTestResult> {
  const started = performance.now()
  const response = await gatewayFetch('/v1/images/generations', options, {
    model: options.model, prompt: options.prompt, n: 1, response_format: 'b64_json',
  })
  const payload = await readJSON(response, options)
  const images = Array.isArray(payload.data) ? payload.data.flatMap((item: Record<string, unknown>) => {
    const src = item && imageSource(item)
    return src ? [{ src, revisedPrompt: typeof item.revised_prompt === 'string' ? item.revised_prompt : undefined }] : []
  }) : []
  const diagnostics = responseDiagnostics(response, options.apiKey)
  if (!images.length) throw new TestCenterError('emptyImage', diagnostics)
  return { images, durationMs: Math.round(performance.now() - started), requestId: diagnostics.requestId ?? '' }
}
