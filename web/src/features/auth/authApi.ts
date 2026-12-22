import {
  apiBaseUrl,
  fetchApi,
  mutateApi,
  type PlayerProfile,
} from '../../api/client'
import type { EventStatus } from '../events/eventsApi'
import type { Theme } from '../theme/themeContext'

export type UserRole = 'applicant' | 'member' | 'admin'

export const roleLabels: Record<UserRole, string> = {
  applicant: 'Applicant',
  member: 'Member',
  admin: 'Admin',
}

export type AccountPlayer = PlayerProfile & {
  playerId: string
}

export type AuthUser = {
  userId: string
  discordId: string
  discordUsername: string
  discordGlobalName: string | null
  discordAvatarUrl: string | null
  role: UserRole
  themePreference: Theme | null
  player: AccountPlayer | null
  canAuthor: boolean
}

export type AuthMeResponse = {
  user: AuthUser | null
}

export type AccountStoryItem = {
  slug: string
  title: string
  excerpt: string
  author: PlayerProfile
  publishedAt: string | null
  isPublished: boolean
  updatedAt: string | null
}

export type AccountEventItem = {
  slug: string
  title: string
  description: string
  organiser: PlayerProfile
  startDate: string
  endDate: string | null
  publishedAt: string | null
  status: EventStatus
  isPublished: boolean
  updatedAt: string | null
}

export type AdminPlayerOption = {
  playerId: string
  minecraftId: string
  username: string
  linkedUserId: string | null
}

export type AdminMembersResponse = {
  members: AuthUser[]
  players: AdminPlayerOption[]
}

export type AdminCreateMemberPayload = {
  discordId: string
  discordUsername?: string
  role: UserRole
  playerId?: string
  minecraftUsername?: string
  minecraftId?: string
}

export type AdminUpdateMemberPayload = {
  role?: UserRole
  playerId?: string
  minecraftUsername?: string
  minecraftId?: string
  unlinkPlayer?: boolean
}

export function discordLoginUrl(nextPath = '/account'): string {
  const safeNext =
    nextPath.startsWith('/') && !nextPath.startsWith('//')
      ? nextPath
      : '/account'
  return `${apiBaseUrl()}/auth/discord/login?next=${encodeURIComponent(safeNext)}`
}

export function fetchCurrentUser(signal?: AbortSignal) {
  return fetchApi<AuthMeResponse>('/auth/me', signal)
}

export function logoutSession() {
  return mutateApi('/auth/logout', 'POST')
}

export function updateAccountPreferences(themePreference: Theme) {
  return mutateApi<{ user: AuthUser }>('/account/preferences', 'PATCH', {
    themePreference,
  })
}

export function linkAccountMinecraft(minecraftUsername: string) {
  return mutateApi<{ user: AuthUser }>('/account/minecraft', 'POST', {
    minecraftUsername,
  })
}

export function unlinkAccountMinecraft() {
  return mutateApi<{ user: AuthUser }>('/account/minecraft', 'DELETE')
}

export function fetchAccountStories(signal?: AbortSignal) {
  return fetchApi<{ stories: AccountStoryItem[] }>('/account/stories', signal)
}

export function fetchAccountEvents(signal?: AbortSignal) {
  return fetchApi<{ events: AccountEventItem[] }>('/account/events', signal)
}

export function fetchAdminMembers(signal?: AbortSignal) {
  return fetchApi<AdminMembersResponse>('/admin/members', signal)
}

export function createAdminMember(payload: AdminCreateMemberPayload) {
  return mutateApi<{ member: AuthUser }>('/admin/members', 'POST', payload)
}

export function updateAdminMember({
  userId,
  payload,
}: {
  userId: string
  payload: AdminUpdateMemberPayload
}) {
  return mutateApi<{ member: AuthUser }>(
    `/admin/members/${encodeURIComponent(userId)}`,
    'PATCH',
    payload,
  )
}
