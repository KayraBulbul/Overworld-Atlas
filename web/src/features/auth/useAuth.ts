import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  createAdminMember,
  fetchAccountEvents,
  fetchAccountStories,
  fetchAdminMembers,
  fetchCurrentUser,
  linkAccountMinecraft,
  logoutSession,
  unlinkAccountMinecraft,
  updateAccountPreferences,
  updateAdminMember,
  type AdminCreateMemberPayload,
  type AdminUpdateMemberPayload,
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
      queryClient.removeQueries({ queryKey: ['account', 'applications'] })
      queryClient.removeQueries({ queryKey: adminMembersQueryKey })
      queryClient.removeQueries({ queryKey: ['admin', 'applications'] })
      queryClient.removeQueries({ queryKey: ['stories', 'detail'] })
      queryClient.removeQueries({ queryKey: ['events', 'detail'] })
      void queryClient.invalidateQueries({ queryKey: ['stories', 'list'] })
      void queryClient.invalidateQueries({ queryKey: ['events', 'list'] })
    },
  })
}

export function useUpdateThemePreference() {
  return useMutation({
    mutationFn: (theme: Theme | null) => updateAccountPreferences(theme),
  })
}

export function useLinkMinecraftAccount() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (minecraftUsername: string) =>
      linkAccountMinecraft(minecraftUsername),
    onSuccess: (data) => {
      queryClient.setQueryData<AuthMeResponse>(authMeQueryKey, {
        user: data.user,
      })
      void queryClient.invalidateQueries({ queryKey: authMeQueryKey })
      void queryClient.invalidateQueries({ queryKey: accountStoriesQueryKey })
      void queryClient.invalidateQueries({ queryKey: accountEventsQueryKey })
      void queryClient.invalidateQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['players'] })
    },
  })
}

export function useUnlinkMinecraftAccount() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: () => unlinkAccountMinecraft(),
    onSuccess: (data) => {
      queryClient.setQueryData<AuthMeResponse>(authMeQueryKey, {
        user: data.user,
      })
      void queryClient.invalidateQueries({ queryKey: authMeQueryKey })
      void queryClient.invalidateQueries({ queryKey: accountStoriesQueryKey })
      void queryClient.invalidateQueries({ queryKey: accountEventsQueryKey })
      void queryClient.invalidateQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['players'] })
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

export function useCreateAdminMember() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: AdminCreateMemberPayload) =>
      createAdminMember(payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: adminMembersQueryKey })
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'applications'],
      })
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
      void queryClient.invalidateQueries({
        queryKey: ['admin', 'applications'],
      })
      void queryClient.invalidateQueries({ queryKey: authMeQueryKey })
      void queryClient.invalidateQueries({ queryKey: ['players'] })
    },
  })
}
