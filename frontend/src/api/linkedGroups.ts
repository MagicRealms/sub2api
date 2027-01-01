import { apiClient } from './client'

export interface GroupLink {
  group_id: number
  image_group_id: number
  luna_group_id: number
  luna_ready: boolean
  catalog_models: string[]
}

export interface LinkPreference {
  disable_image: boolean
  disable_luna: boolean
}

export interface LinkSettings {
  links: GroupLink[]
  preferences: Record<number, LinkPreference>
}

export const defaultLinks = (): LinkSettings => ({ links: [], preferences: {} })
export const defaultPreference = (): LinkPreference => ({ disable_image: false, disable_luna: false })

export async function getKeyLinks(signal?: AbortSignal): Promise<LinkSettings> {
  const { data } = await apiClient.get<LinkSettings>('/groups/linked-routes', { signal })
  return data
}

export async function setKeyLinks(id: number, pref: LinkPreference) {
  await apiClient.put(`/keys/${id}/linked-routes`, pref)
}

export async function getAdminLinks(): Promise<GroupLink[]> {
  const { data } = await apiClient.get<GroupLink[]>('/admin/groups/linked-routes')
  return data
}

export async function saveGroupLink(link: GroupLink) {
  await apiClient.put(`/admin/groups/${link.group_id}/linked-routes`, link)
}

// Keep explicit IDs separate from derived ones, including while editing.
export function linkedTargets(ids: number[], links: GroupLink[], pref = defaultPreference()) {
  const seen = new Set(ids)
  const targets: { id: number; kind: keyof LinkPreference; enabled: boolean; ready: boolean }[] = []
  const add = (id: number, kind: keyof LinkPreference, ready: boolean) => {
    if (!id || seen.has(id)) return
    seen.add(id)
    targets.push({ id, kind, enabled: !pref[kind], ready })
  }
  for (const id of ids) {
    const link = links.find(l => l.group_id === id)
    if (!link) continue
    add(link.image_group_id, 'disable_image', true)
    add(link.luna_group_id, 'disable_luna', link.luna_ready)
  }
  return targets
}

export function effectiveGroupIDs(ids: number[], settings: LinkSettings, key: number) {
  const extra = linkedTargets(ids, settings.links, settings.preferences[key])
  return [...ids, ...extra.filter(t => t.enabled && t.ready).map(t => t.id)]
}
