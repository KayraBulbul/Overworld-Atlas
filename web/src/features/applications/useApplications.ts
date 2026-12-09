import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { adminMembersQueryKey, authMeQueryKey } from '../auth/useAuth'
import {
  approveAdminApplication,
  denyAdminApplication,
  fetchAccountApplications,
  fetchAdminApplications,
  startApplication,
  submitApplication,
  withdrawApplication,
  type AdminApplicationStatusFilter,
  type AdminApproveApplicationPayload,
  type AdminDenyApplicationPayload,
  type SubmitApplicationPayload,
} from './applicationsApi'

export const accountApplicationsQueryKey = ['account', 'applications'] as const
export const adminApplicationsQueryKey = ['admin', 'applications'] as const

export function useAccountApplications(enabled: boolean) {
  return useQuery({
    queryKey: accountApplicationsQueryKey,
    queryFn: ({ signal }) => fetchAccountApplications(signal),
    enabled,
  })
}

export function useStartApplication() {
  return useMutation({
    mutationFn: (payload: SubmitApplicationPayload) =>
      startApplication(payload),
  })
}

export function useSubmitApplication() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: SubmitApplicationPayload) =>
      submitApplication(payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: accountApplicationsQueryKey,
      })
      void queryClient.invalidateQueries({ queryKey: authMeQueryKey })
    },
  })
}

export function useWithdrawApplication() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (applicationId: string) => withdrawApplication(applicationId),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: accountApplicationsQueryKey,
      })
    },
  })
}

export function useAdminApplications(
  status: AdminApplicationStatusFilter,
  enabled: boolean,
) {
  return useQuery({
    queryKey: [...adminApplicationsQueryKey, status] as const,
    queryFn: ({ signal }) => fetchAdminApplications(status, signal),
    staleTime: 60_000,
    enabled,
  })
}

export function useApproveAdminApplication() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({
      applicationId,
      payload,
    }: {
      applicationId: string
      payload?: AdminApproveApplicationPayload
    }) => approveAdminApplication(applicationId, payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: adminApplicationsQueryKey,
      })
      void queryClient.invalidateQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['players'] })
    },
  })
}

export function useDenyAdminApplication() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({
      applicationId,
      payload,
    }: {
      applicationId: string
      payload?: AdminDenyApplicationPayload
    }) => denyAdminApplication(applicationId, payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: adminApplicationsQueryKey,
      })
    },
  })
}
