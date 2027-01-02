import type { GroupPlatform } from '@/types'
import { getPlatformSpec } from '@/constants/platformCatalog'
import { buildCodexApiKeyAuthConfig } from '@/utils/codexAuthConfig'

export const OPENAI_CC_SWITCH_CODEX_MODEL = 'gpt-6.1-sol'
export const GROK_CC_SWITCH_MODEL = 'grok-4.5'

export const ccSwitchClientNames = {
  claude: 'Claude Code', gemini: 'Gemini CLI', 'codex-http': 'Codex (HTTP)', 'codex-websocket': 'Codex (WebSocket)',
  agy: 'Antigravity', grokbuild: 'Grok Build', dsh: 'DeepSeek Harness', kimi: 'Kimi Code',
  mcode: 'MiniMax Code', zcode: 'ZCode', opencode: 'OpenCode'
} as const
export type CcSwitchClientType = keyof typeof ccSwitchClientNames

// App IDs belong to CC Switch. The gateway protocol alone does not identify
// the destination (several native apps speak Chat Completions).
export function ccSwitchClients(platform?: GroupPlatform | null): CcSwitchClientType[] {
  switch (platform) {
    case 'openai': return ['codex-http', 'codex-websocket']
    case 'anthropic': return ['claude']
    case 'gemini': return ['gemini']
    case 'antigravity': return ['agy', 'gemini', 'claude']
    case 'grok': return ['grokbuild']
    case 'deepseek': return ['dsh']
    case 'kimi': return ['kimi']
    case 'minimax': return ['mcode']
    case 'zhipu': return ['zcode']
    case 'composite': return ['codex-http', 'claude', 'gemini']
    default: {
      const gateway = getPlatformSpec(platform)?.gateway
      return gateway === 'openai' || gateway === 'anthropic' ? ['opencode'] : []
    }
  }
}

export function ccSwitchNeedsModel(client: string): boolean {
  return ['dsh', 'kimi', 'mcode', 'zcode', 'opencode'].includes(client)
}

export function isConcreteCcSwitchModel(model: string): boolean {
  return model.length > 0 && model.length <= 256 && !/[\s*?]/.test(model) && !/[\p{Cc}]/u.test(model)
}

export interface CcSwitchImportConfig {
  app: string
  apiFormat?: 'openai_chat' | 'gemini_native' | 'anthropic'
  endpoint: string
  model?: string
}

export interface CcSwitchImportDeeplinkInput {
  baseUrl: string
  platform?: GroupPlatform | null
  clientType: CcSwitchClientType
  providerName: string
  apiKey: string
  usageScript: string
  defaultModel?: string
}

/**
 * Balance query CC Switch runs against the imported provider. CC Switch fills
 * `{{baseUrl}}` with the provider's base URL as stored — Codex and Grok imports
 * carry a trailing `/v1` (see `withV1Endpoint`), Claude ones do not, and users
 * may edit it either way afterwards — then evaluates the script, so the URL
 * strips an existing `/v1` instead of blindly appending one (`/v1/v1/usage`
 * is a 404 and CC Switch shows "query failed").
 */
export const CC_SWITCH_USAGE_SCRIPT = `({
    request: {
      url: "{{baseUrl}}".replace(/\\/+$/, "").replace(/\\/v1$/, "") + "/v1/usage",
      method: "GET",
      headers: { "Authorization": "Bearer {{apiKey}}" }
    },
    extractor: function(response) {
      const remaining = response?.remaining ?? response?.quota?.remaining ?? response?.balance;
      const unit = response?.unit ?? response?.quota?.unit ?? "USD";
      return {
        isValid: response?.is_active ?? response?.isValid ?? true,
        remaining,
        unit
      };
    }
  })`

function withV1Endpoint(baseUrl: string): string {
  const normalizedBaseUrl = baseUrl.replace(/\/+$/, '')
  return normalizedBaseUrl.endsWith('/v1') ? normalizedBaseUrl : `${normalizedBaseUrl}/v1`
}

function withoutTrailingSlashes(baseUrl: string): string {
  return baseUrl.replace(/\/+$/, '')
}

export function resolveCcSwitchImportConfig(
  platform: GroupPlatform | undefined | null,
  clientType: CcSwitchClientType,
  baseUrl: string
): CcSwitchImportConfig {
  const clients = ccSwitchClients(platform)
  const client = clients.length === 1 ? clients[0] : platform === 'openai' && clientType !== 'codex-websocket' ? 'codex-http' : clientType
  if (!clients.includes(client) && !(platform === 'composite' && client === 'codex-websocket')) {
    throw new Error('Unsupported CC Switch destination')
  }
  const root = withoutTrailingSlashes(baseUrl).replace(/\/v1$/, '')
  if (platform === 'antigravity') {
    return { app: client, endpoint: root + '/antigravity', apiFormat: client === 'claude' ? 'anthropic' : 'gemini_native' }
  }
  if (client === 'codex-http' || client === 'codex-websocket') {
    return { app: 'codex', endpoint: withoutTrailingSlashes(baseUrl), model: OPENAI_CC_SWITCH_CODEX_MODEL }
  }
  if (client === 'grokbuild') {
    return { app: 'grokbuild', endpoint: withV1Endpoint(baseUrl), model: GROK_CC_SWITCH_MODEL }
  }
  if (client === 'claude' || client === 'gemini') return { app: client, endpoint: root }
  const messages = getPlatformSpec(platform)?.gateway === 'anthropic'
  return { app: client, endpoint: messages ? root : withV1Endpoint(baseUrl), apiFormat: messages ? 'anthropic' : 'openai_chat' }
}

export function buildCcSwitchImportDeeplink(input: CcSwitchImportDeeplinkInput): string {
  const config = resolveCcSwitchImportConfig(input.platform, input.clientType, input.baseUrl)
  const model = input.defaultModel?.trim() || ''
  if (ccSwitchNeedsModel(config.app)) {
    if (!isConcreteCcSwitchModel(model)) throw new Error('Select a model for CC Switch')
    config.model = model
  } else if (config.model && isConcreteCcSwitchModel(model)) {
    config.model = model
  }
  // Never include private key labels or group names in the provider display name.
  const clientBrand = config.app === 'codex' ? 'OpenAI' : config.app === 'gemini' ? 'Gemini' : 'Anthropic'
  const brand = getPlatformSpec(input.platform)?.display_name || clientBrand
  const site = input.providerName.trim()
  const name = site && !/^sub2api$/i.test(site) && site.toLowerCase() !== brand.toLowerCase()
    ? `${site} · ${brand}`
    : brand
  const entries: [string, string][] = [
    ['resource', 'provider'],
    ['app', config.app],
    ['name', name],
    ['homepage', input.baseUrl],
    ['endpoint', config.endpoint],
    ['apiKey', input.apiKey],
    ['configFormat', 'json'],
    ['usageEnabled', 'true'],
    ['usageScript', btoa(input.usageScript)],
    ['usageAutoInterval', '30']
  ]

  // CC Switch 4.0.10+ fetches the image itself. Use the public, first-party
  // PNG, independent of any API endpoint chosen in the connection dialog.
  entries.push(['iconUrl', 'https://codex.magicrealms.top/sunworld-email-avatar.png'])

  if (config.apiFormat) entries.push(['apiFormat', config.apiFormat])
  if (config.model) {
    entries.splice(2, 0, ['model', config.model])
  }

  if (config.app === 'codex') {
    // CC Switch's embedded-config import preserves provider auth and headers.
    // It deliberately leaves global [features] settings to the user.
    const transport = input.clientType === 'codex-http' || input.clientType === 'codex-websocket'
      ? `supports_websockets = ${input.clientType === 'codex-websocket'}\n`
      : ''
    // Keep a distinct ID for the relay so it cannot shadow the built-in OpenAI provider.
    const codexConfig = `model_provider = "openai_relay"
model = ${JSON.stringify(config.model)}
web_search = "live"

[model_providers.openai_relay]
name = ${JSON.stringify(brand)}
base_url = ${JSON.stringify(config.endpoint)}
wire_api = "responses"
${transport}${buildCodexApiKeyAuthConfig(input.apiKey)}
`
    const payload = JSON.stringify({ config: codexConfig })
    const bytes = new TextEncoder().encode(payload)
    entries.push(['config', btoa(Array.from(bytes, (byte) => String.fromCharCode(byte)).join(''))])
  }

  return `ccswitch://v1/import?${new URLSearchParams(entries).toString()}`
}
