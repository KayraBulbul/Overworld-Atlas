import { fetchApi, mutateApi } from '../../api/client'
import type { AuthUser, UserRole } from '../auth/authApi'

export type ApplicationStatus = 'pending' | 'approved' | 'denied' | 'withdrawn'

export type AccountApplication = {
  applicationId: string
  minecraftUsername: string
  minecraftUuid: string | null
  introduction: string
  rulesAcceptedAt: string
  status: ApplicationStatus
  decisionReason: string | null
  reviewedAt: string | null
  createdAt: string
  updatedAt: string
}

export type AccountApplicationsResponse = {
  latest: AccountApplication | null
  applications: AccountApplication[]
}

export type AdminApplicationApplicant = {
  userId: string
  discordId: string
  discordUsername: string
  discordGlobalName: string | null
  discordAvatarUrl: string | null
  role: UserRole
}

export type AdminApplicationReviewer = {
  userId: string
  discordUsername: string
  discordGlobalName: string | null
}

export type AdminApplication = {
  applicationId: string
  applicant: AdminApplicationApplicant
  minecraftUsername: string
  minecraftUuid: string | null
  introduction: string
  rulesAcceptedAt: string
  status: ApplicationStatus
  decisionReason: string | null
  adminNote: string | null
  reviewer: AdminApplicationReviewer | null
  reviewedAt: string | null
  createdAt: string
  updatedAt: string
}

export type AdminApplicationsResponse = {
  applications: AdminApplication[]
  pendingCount: number
}

export type SubmitApplicationPayload = {
  minecraftUsername: string
  introduction: string
  rulesAccepted: boolean
}

export type AdminApproveApplicationPayload = {
  minecraftUsername?: string
  minecraftId?: string
  decisionReason?: string
  adminNote?: string
}

export type AdminDenyApplicationPayload = {
  decisionReason?: string
  adminNote?: string
}

export type AdminApplicationStatusFilter = ApplicationStatus | 'all'

export function startApplication(
  payload: SubmitApplicationPayload,
): Promise<{ authorizeUrl: string }> {
  return mutateApi<{ authorizeUrl: string }>(
    '/applications/start',
    'POST',
    payload,
  )
}

export const applicationNavigation = {
  redirectTo(url: string) {
    window.location.assign(url)
  },
}

export function submitApplication(
  payload: SubmitApplicationPayload,
): Promise<{ application: AccountApplication }> {
  return mutateApi<{ application: AccountApplication }>(
    '/applications',
    'POST',
    payload,
  )
}

export function fetchAccountApplications(
  signal?: AbortSignal,
): Promise<AccountApplicationsResponse> {
  return fetchApi<AccountApplicationsResponse>('/account/applications', signal)
}

export function withdrawApplication(
  applicationId: string,
): Promise<{ application: AccountApplication }> {
  return mutateApi<{ application: AccountApplication }>(
    `/account/applications/${encodeURIComponent(applicationId)}/withdraw`,
    'POST',
  )
}

export function fetchAdminApplications(
  status: AdminApplicationStatusFilter = 'pending',
  signal?: AbortSignal,
): Promise<AdminApplicationsResponse> {
  const params = new URLSearchParams()
  if (status && status !== 'all') {
    params.set('status', status)
  } else {
    params.set('status', 'all')
  }
  return fetchApi<AdminApplicationsResponse>(
    `/admin/applications?${params.toString()}`,
    signal,
  )
}

export function approveAdminApplication(
  applicationId: string,
  payload: AdminApproveApplicationPayload = {},
): Promise<{ application: AdminApplication; member: AuthUser }> {
  return mutateApi<{ application: AdminApplication; member: AuthUser }>(
    `/admin/applications/${encodeURIComponent(applicationId)}/approve`,
    'POST',
    payload,
  )
}

export function denyAdminApplication(
  applicationId: string,
  payload: AdminDenyApplicationPayload = {},
): Promise<{ application: AdminApplication }> {
  return mutateApi<{ application: AdminApplication }>(
    `/admin/applications/${encodeURIComponent(applicationId)}/deny`,
    'POST',
    payload,
  )
}
