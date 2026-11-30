const logos = import.meta.glob<string>('../assets/platform-logos/*.svg', {
  eager: true,
  import: 'default',
  query: '?url',
})

const aliases = new Map([
  ['claude', 'anthropic'],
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
  return logos[`../assets/platform-logos/${aliases.get(name) ?? name}.svg`]
}
