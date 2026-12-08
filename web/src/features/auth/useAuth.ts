import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  fetchAccountEvents,
  fetchAccountStories,
  fetchAdminMembers,
  fetchCurrentUser,
  logoutSession,
  updateAccountPreferences,
  updateAdminMember,
  upsertAdminMember,
  type AdminUpdateMemberPayload,
  type AdminUpsertMemberPayload,
  type AuthMeResponse,
} from './authApi'
import type { Theme } from '../theme/themeContext'

export const authMeQueryKey = ['auth', 'me'] as const
export const accountStoriesQueryKey = ['account', 'stories'] as const
export const accountEventsQueryKey = ['account', 'events'] as const
export const adminMembersQueryKey = ['admin', 'members'] as const

export function useCurrentUser() {
  return useQuery({
    queryKey: authMeQueryKey,
    queryFn: ({ signal }) => fetchCurrentUser(signal),
    staleTime: 60_000,
    retry: false,
  })
}

export function useLogout() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: () => logoutSession(),
    onSuccess: () => {
      queryClient.setQueryData<AuthMeResponse>(authMeQueryKey, { user: null })
      queryClient.removeQueries({ queryKey: accountStoriesQueryKey })
      queryClient.removeQueries({ queryKey: accountEventsQueryKey })
      queryClient.removeQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['stories'] })
      void queryClient.invalidateQueries({ queryKey: ['events'] })
    },
  })
}

export function useUpdateThemePreference() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (theme: Theme | null) => updateAccountPreferences(theme),
    onSuccess: (data) => {
      queryClient.setQueryData<AuthMeResponse>(authMeQueryKey, {
        user: data.user,
      })
    },
  })
}

export function useAccountStories(enabled: boolean) {
  return useQuery({
    queryKey: accountStoriesQueryKey,
    queryFn: ({ signal }) => fetchAccountStories(signal),
    enabled,
  })
}

export function useAccountEvents(enabled: boolean) {
  return useQuery({
    queryKey: accountEventsQueryKey,
    queryFn: ({ signal }) => fetchAccountEvents(signal),
    enabled,
  })
}

export function useAdminMembers(enabled: boolean) {
  return useQuery({
    queryKey: adminMembersQueryKey,
    queryFn: ({ signal }) => fetchAdminMembers(signal),
    enabled,
  })
}

export function useUpsertAdminMember() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: AdminUpsertMemberPayload) =>
      upsertAdminMember(payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({ queryKey: authMeQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['players'] })
    },
  })
}

export function useUpdateAdminMember() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({
      userId,
      payload,
    }: {
      userId: string
      payload: AdminUpdateMemberPayload
    }) => updateAdminMember(userId, payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({ queryKey: authMeQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['players'] })
    },
  })
}
