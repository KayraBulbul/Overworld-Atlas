import { useMutation, useQuery } from '@tanstack/react-query'
import { useCacheMutation } from '../../api/useCacheMutation'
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
} from './applicationsApi'

const accountApplicationsQueryKey = ['account', 'applications'] as const
const adminApplicationsQueryKey = ['admin', 'applications'] as const

export function useAccountApplications(enabled: boolean) {
  return useQuery({
    queryKey: accountApplicationsQueryKey,
    queryFn: ({ signal }) => fetchAccountApplications(signal),
    enabled,
  })
}

export function useStartApplication() {
  return useMutation({ mutationFn: startApplication })
}

export function useSubmitApplication() {
  return useCacheMutation(submitApplication, [
    accountApplicationsQueryKey,
    authMeQueryKey,
  ])
}

export function useWithdrawApplication() {
  return useCacheMutation(withdrawApplication, [accountApplicationsQueryKey])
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
  return useCacheMutation(approveAdminApplication, [
    adminApplicationsQueryKey,
    adminMembersQueryKey,
    ['players'],
  ])
}

export function useDenyAdminApplication() {
  return useCacheMutation(denyAdminApplication, [adminApplicationsQueryKey])
}
