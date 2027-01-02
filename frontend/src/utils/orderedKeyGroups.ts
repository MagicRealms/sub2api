import type { GroupPlatform, SubscriptionType } from '@/types'

export const MAX_KEY_GROUPS = 16

export interface OrderedGroupOption {
  value: number
  label: string
  platform: GroupPlatform
  description?: string | null
  rate?: number
  userRate?: number | null
  memberRate?: number
  subscriptionType?: SubscriptionType
  peakRateEnabled?: boolean
  peakStart?: string
  peakEnd?: string
  peakRateMultiplier?: number
  allowImageGeneration?: boolean
}

export function keyGroupRateLabel(option: OrderedGroupOption | undefined, subscriptionLabel: string) {
  if (option?.subscriptionType === 'subscription') return subscriptionLabel
  const rate = option?.userRate ?? option?.rate
  return rate == null ? '' : `${option?.memberRate != null ? 'VIP ' : ''}${rate}x`
}

export function sortKeyGroupOptions(options: OrderedGroupOption[]): OrderedGroupOption[] {
  const comparableRate = (option: OrderedGroupOption) => {
    const rate = option.userRate ?? option.rate
    return option.subscriptionType !== 'subscription' && rate != null && Number.isFinite(rate)
      ? rate
      : Number.POSITIVE_INFINITY
  }

  return [...options].sort((left, right) => {
    const imagePriority = Number(Boolean(right.allowImageGeneration)) - Number(Boolean(left.allowImageGeneration))
    if (imagePriority) return imagePriority

    const leftRate = comparableRate(left)
    const rightRate = comparableRate(right)
    return leftRate === rightRate ? 0 : leftRate - rightRate
  })
}

export function searchKeyGroupOptions(options: OrderedGroupOption[], searchText: string) {
  const query = searchText.trim().toLocaleLowerCase()
  if (!query) return options
  return options.filter(option =>
    option.label.toLocaleLowerCase().includes(query) ||
    option.description?.toLocaleLowerCase().includes(query)
  )
}

export function moveKeyGroup(ids: number[], from: number, to: number): number[] | null {
  const id = ids[from]
  if (id === undefined || to < 0 || to >= ids.length || from === to) return null
  const next = [...ids]
  next.splice(from, 1)
  next.splice(to, 0, id)
  return next
}
