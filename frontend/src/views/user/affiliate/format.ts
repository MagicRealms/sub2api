const precise = new Intl.NumberFormat('en-US', {
  style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 8,
})

export function money(amount?: number | null): string {
  if (amount == null || !Number.isFinite(amount)) return '—'
  return precise.format(amount)
}

export function percent(value?: number | null): string {
  if (value == null || !Number.isFinite(value)) return '—'
  return Number(value.toFixed(8)) + '%'
}
