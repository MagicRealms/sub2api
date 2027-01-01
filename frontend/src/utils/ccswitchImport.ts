import type { GroupPlatform } from '@/types'
import { getPlatformSpec } from '@/constants/platformCatalog'
import { buildCodexApiKeyAuthConfig } from '@/utils/codexAuthConfig'

export const OPENAI_CC_SWITCH_CODEX_MODEL = 'gpt-6.1-sol'
export const GROK_CC_SWITCH_MODEL = 'grok-4.5'

export type CcSwitchClientType = 'claude' | 'gemini' | 'codex-http' | 'codex-websocket'

export interface CcSwitchImportConfig {
  app: string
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
  switch (platform || 'anthropic') {
    case 'antigravity':
      return {
        app: clientType === 'gemini' ? 'gemini' : 'claude',
        endpoint: `${baseUrl.replace(/\/+$/, '')}/antigravity`
      }
    case 'openai':
      return {
        app: 'codex',
        // CC Switch's Codex provider appends the OpenAI-compatible path itself.
        // Passing /v1 here can make the client request /v1/v1/....
        endpoint: withoutTrailingSlashes(baseUrl),
        model: OPENAI_CC_SWITCH_CODEX_MODEL
      }
    case 'composite':
      // Composite keys serve /v1/messages, /v1/responses and /v1beta, so the
      // client chosen in the import dialog decides the CC Switch app.
      if (clientType === 'gemini') {
        return {
          app: 'gemini',
          endpoint: baseUrl
        }
      }
      if (clientType === 'codex-http' || clientType === 'codex-websocket') {
        return {
          app: 'codex',
          endpoint: withoutTrailingSlashes(baseUrl),
          model: OPENAI_CC_SWITCH_CODEX_MODEL
        }
      }
      return {
        app: 'claude',
        endpoint: baseUrl
      }
    case 'gemini':
      return {
        app: 'gemini',
        endpoint: baseUrl
      }
    case 'grok':
      return {
        app: 'grokbuild',
        endpoint: withV1Endpoint(baseUrl),
        model: GROK_CC_SWITCH_MODEL
      }
    default:
      return {
        app: 'claude',
        endpoint: baseUrl
      }
  }
}

export function buildCcSwitchImportDeeplink(input: CcSwitchImportDeeplinkInput): string {
  const config = resolveCcSwitchImportConfig(input.platform, input.clientType, input.baseUrl)
  if (config.app === 'codex' && input.platform === 'openai' && input.defaultModel) config.model = input.defaultModel
  // Composite keys follow the selected client. Never include the key's
  // private label, group name or credentials in a provider's display name.
  const clientBrand = config.app === 'codex' ? 'OpenAI' : config.app === 'gemini' ? 'Gemini' : 'Anthropic'
  const brand = input.platform === 'composite'
    ? clientBrand
    : getPlatformSpec(input.platform)?.display_name || clientBrand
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
