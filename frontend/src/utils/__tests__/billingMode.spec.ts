import { describe, expect, it } from 'vitest'
import {
  BILLING_MODE_IMAGE,
  BILLING_MODE_TOKEN,
  BILLING_MODE_VIDEO,
  getDisplayBillingMode,
  getBillingModeLabel,
  getBillingModeBadgeLabel,
  isImageUsage
} from '../billingMode'

describe('billingMode helpers', () => {
  it('shortens the image badge without losing its billing mode', () => {
    const mode = getDisplayBillingMode({ image_count: 3, billing_mode: BILLING_MODE_IMAGE })
    expect(mode).toBe(BILLING_MODE_IMAGE)
    expect(getBillingModeBadgeLabel(mode, key => key)).toBe('admin.usage.billingModePerRequest')
    expect(getBillingModeLabel(mode, key => key)).toBe('admin.usage.billingModeImage')
  })

  it('prefers explicit video mode over image_count', () => {
    expect(
      getDisplayBillingMode({ image_count: 1, billing_mode: BILLING_MODE_VIDEO })
    ).toBe(BILLING_MODE_VIDEO)
    expect(isImageUsage({ image_count: 1, billing_mode: BILLING_MODE_VIDEO })).toBe(false)
  })

  it('infers image when image_count set and mode missing', () => {
    expect(getDisplayBillingMode({ image_count: 2, billing_mode: null })).toBe(BILLING_MODE_IMAGE)
  })

  it('keeps token mode even with image_count', () => {
    expect(
      getDisplayBillingMode({ image_count: 1, billing_mode: BILLING_MODE_TOKEN })
    ).toBe(BILLING_MODE_TOKEN)
  })
})
