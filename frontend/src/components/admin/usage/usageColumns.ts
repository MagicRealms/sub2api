import type { Column } from '@/components/common/types'

// Keep the same order in both views and in the time-series drill-down.
export const compactColumnKeys = new Set([
  'record', 'created_at', 'user', 'api_key', 'group', 'model', 'stream',
  'tokens', 'cost', 'rate', 'latency', 'prices'
])

export function usageColumns(t: (key: string) => string, admin: boolean): Column[] {
  const columns: Column[] = []
  const add = (key: string, label: string, sortable = false) => {
    columns.push({ key, label: t(label), sortable })
  }
  add('record', 'usage.type')
  add('created_at', 'usage.time', true)
  if (admin) {
    add('user', 'admin.usage.user')
    add('username', 'admin.usage.username')
  }
  add('api_key', 'usage.apiKeyFilter')
  add('group', 'admin.usage.group')
  if (admin) add('account', 'admin.usage.account')
  add('model', 'usage.model', true)
  add('reasoning_effort', 'usage.reasoningEffort')
  add('stream', 'usage.record.mode')
  add('billing_mode', 'admin.usage.billingMode')
  add('tokens', 'usage.tokens')
  add('cost', 'usage.record.amount')
  add('rate', 'usage.rate')
  add('latency', 'usage.duration')
  add('prices', 'usage.record.prices')
  add('endpoint', 'usage.endpoint')
  if (admin) {
    add('request_id', 'admin.usage.requestId')
    add('upstream_request_id', 'admin.usage.upstreamRequestId')
  }
  add('user_agent', 'usage.userAgent')
  add('ip_address', 'admin.usage.ipAddress')
  return columns
}
