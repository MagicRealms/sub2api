const logos = import.meta.glob<string>('../assets/platform-logos/*.{svg,png}', {
  eager: true,
  import: 'default',
  query: '?url',
})

const aliases = new Map([
  ['claude', 'anthropic'],
  ['route_relay', 'composite'],
  ['moonshot', 'kimi'],
  ['moonshotai', 'kimi'],
  ['xai', 'grok'],
  ['xiaomimimo', 'mimo'],
  ['xiaomi_mimo', 'mimo'],
  ['alibaba_cloud', 'alibabacloud'],
])

export function getPlatformLogo(platform?: string): string | undefined {
  const name = platform?.trim().toLowerCase()
  if (!name) return undefined
  const path = `../assets/platform-logos/${aliases.get(name) ?? name}`
  return logos[`${path}.svg`] ?? logos[`${path}.png`]
}
