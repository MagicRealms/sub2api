const gatewayReasons = {
  gateway_error: 'requestFailed',
  request_body_empty: 'requestBodyEmpty',
  invalid_json: 'invalidJSON',
  invalid_request: 'invalidRequest',
  model_required: 'modelRequired',
  invalid_stream: 'invalidStream',
  endpoint_not_supported: 'endpointNotSupported',
  tools_require_responses: 'toolsRequireResponses',
  invalid_tool_context: 'invalidToolContext',
  context_length_exceeded: 'contextTooLong',
  invalid_previous_response_id: 'invalidPreviousResponseId',
  previous_response_not_found: 'previousResponseUnavailable',
  continuation_not_supported: 'continuationNotSupported',
  INVALID_API_KEY: 'invalidKey',
  API_KEY_REQUIRED: 'invalidKey',
  API_KEY_DISABLED: 'keyDisabled',
  API_KEY_EXPIRED: 'keyExpired',
  API_KEY_QUOTA_EXHAUSTED: 'keyQuotaExhausted',
  USER_INACTIVE: 'userInactive',
  GROUP_NOT_ALLOWED: 'groupUnavailable',
  GROUP_DISABLED: 'groupUnavailable',
  GROUP_DELETED: 'groupUnavailable',
  ACCESS_DENIED: 'ipRestricted',
  SUBSCRIPTION_NOT_FOUND: 'subscriptionUnavailable',
  SUBSCRIPTION_INVALID: 'subscriptionUnavailable',
  USAGE_LIMIT_EXCEEDED: 'usageLimit',
  api_key_window_limit: 'keyWindowLimit',
  INSUFFICIENT_BALANCE: 'insufficientBalance',
  image_generation_not_allowed: 'imageNotAllowed',
  model_not_found: 'modelNotFound',
  content_policy: 'contentFiltered',
  INVALID_AUTH_RATE_LIMITED: 'authRateLimited',
  api_key_in_query_deprecated: 'invalidKey',
  rate_limit_exceeded: 'rateLimited',
  gateway_queue_full: 'queueFull',
  gateway_concurrency_limit: 'concurrencyLimit',
  request_too_large: 'requestTooLarge',
  model_pricing_unavailable: 'pricingUnavailable',
  billing_service_error: 'billingUnavailable',
  API_KEY_AUTH_OVERLOADED: 'keyAuthUnavailable',
  no_available_route: 'noAvailableRoute',
  service_busy: 'serviceBusy',
  service_access_failed: 'serviceAccessFailed',
  service_connection_failed: 'serviceConnectionFailed',
  invalid_model_response: 'invalidModelResponse',
  model_response_read_failed: 'modelResponseReadFailed',
  first_output_timeout: 'firstOutputTimeout',
  service_timeout: 'serviceTimeout',
  model_service_unavailable: 'modelServiceUnavailable',
  upstream_stream_truncated: 'incompleteStream',
  upstream_stream_read_error: 'incompleteStream',
  upstream_http2_stream_error: 'incompleteStream',
} as const

const httpErrors = {
  400: 'invalidRequest',
  401: 'authenticationFailed',
  403: 'permissionDenied',
  404: 'resourceNotFound',
  408: 'serviceTimeout',
  413: 'requestTooLarge',
  429: 'rateLimited',
  502: 'modelServiceUnavailable',
  503: 'serviceUnavailable',
  504: 'serviceTimeout',
} as const

type TestCenterErrorKind = typeof gatewayReasons[keyof typeof gatewayReasons] | typeof httpErrors[keyof typeof httpErrors] |
  'requestFailed' | 'networkError' | 'invalidResponse' | 'emptyReply' | 'emptyImage'

interface Diagnostics {
  requestId?: string
  status?: number
  reason?: string
  gatewayCode?: string
  retryAfter?: number
}

const retryable: ReadonlySet<TestCenterErrorKind> = new Set([
  'requestFailed', 'networkError', 'invalidResponse', 'rateLimited', 'authRateLimited', 'queueFull', 'concurrencyLimit',
  'billingUnavailable', 'keyAuthUnavailable', 'noAvailableRoute', 'serviceBusy', 'serviceAccessFailed',
  'serviceConnectionFailed', 'invalidModelResponse', 'modelResponseReadFailed', 'firstOutputTimeout', 'serviceTimeout',
  'modelServiceUnavailable', 'serviceUnavailable', 'incompleteStream',
])
const manageKey: ReadonlySet<TestCenterErrorKind> = new Set([
  'authenticationFailed', 'invalidKey', 'keyDisabled', 'keyExpired', 'keyQuotaExhausted', 'keyWindowLimit',
  'groupUnavailable', 'ipRestricted', 'imageNotAllowed', 'endpointNotSupported', 'toolsRequireResponses',
])

export class TestCenterError extends Error {
  constructor(readonly code: TestCenterErrorKind, readonly diagnostics: Diagnostics = {}, readonly publicMessage = '') {
    super(code)
    this.name = 'TestCenterError'
  }

  get requestId() { return this.diagnostics.requestId ?? '' }
  get retryable() { return retryable.has(this.code) }
  get manageKey() { return manageKey.has(this.code) }
}

export function asTestCenterError(error: unknown): TestCenterError {
  return error instanceof TestCenterError ? error : new TestCenterError('requestFailed')
}

export function gatewayErrorKindForReason(reason: string): TestCenterErrorKind | undefined {
  if (Object.prototype.hasOwnProperty.call(gatewayReasons, reason)) {
    return gatewayReasons[reason as keyof typeof gatewayReasons]
  }
}

function publicToken(value: unknown, key: string): string | undefined {
  if (typeof value !== 'string' || !/^[a-z0-9][a-z0-9_-]{0,127}$/i.test(value) ||
      /^sk-/i.test(value) || (key && value.includes(key))) return
  return value
}

export function responseDiagnostics(response: Response, key: string): Diagnostics {
  const retryAfter = response.headers.get('retry-after')?.trim()
  let seconds: number | undefined
  if (retryAfter) {
    const delay = /^\d+$/.test(retryAfter) ? Number(retryAfter) : Math.ceil((Date.parse(retryAfter) - Date.now()) / 1000)
    if (delay > 0 && delay <= 7 * 24 * 60 * 60) seconds = delay
  }
  return {
    requestId: publicToken(response.headers.get('x-client-request-id'), key) ?? publicToken(response.headers.get('x-request-id'), key),
    status: response.ok ? undefined : response.status,
    retryAfter: seconds,
  }
}

function httpErrorKind(status?: number): TestCenterErrorKind {
  if (status && Object.prototype.hasOwnProperty.call(httpErrors, status)) return httpErrors[status as keyof typeof httpErrors]
  return status && status >= 500 ? 'serviceUnavailable' : 'requestFailed'
}

function errorObject(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' ? value as Record<string, unknown> : {}
}

export function testGatewayError(payload: unknown, key: string, diagnostics: Diagnostics): TestCenterError {
  const root = errorObject(payload)
  const detail = errorObject(root.error ?? errorObject(root.response).error ?? root)
  const reason = publicToken(detail.reason, key)
  const gatewayCode = publicToken(detail.code, key) ?? publicToken(detail.type, key)
  const display = {
    ...diagnostics,
    requestId: diagnostics.requestId ?? publicToken(root.request_id ?? detail.request_id, key),
    gatewayCode,
  }
  const kind = reason && gatewayErrorKindForReason(reason)
  if (kind) {
    const message = detail.message_customized === true && typeof detail.message === 'string' &&
      detail.message.length <= 1024 && (!key || !detail.message.includes(key))
      ? detail.message.replace(/^太阳新世界（codex\.magicrealms\.top）：/, '')
      : ''
    return new TestCenterError(kind, { ...display, reason }, message)
  }
  // Support a previously deployed gateway during a rolling update. Its public
  // privacy middleware preserves these exact messages only for local errors.
  if ((detail.code === 'INSUFFICIENT_BALANCE' && detail.message === 'Insufficient account balance') ||
      (detail.type === 'billing_error' && detail.message === 'insufficient balance')) {
    return new TestCenterError('insufficientBalance', { ...display, reason: 'INSUFFICIENT_BALANCE' })
  }
  return new TestCenterError(httpErrorKind(diagnostics.status), display)
}
