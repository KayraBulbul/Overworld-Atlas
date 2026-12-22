import { useMutation, useQuery, type QueryClient } from '@tanstack/react-query'
import { useCacheMutation } from '../../api/useCacheMutation'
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
  type AuthMeResponse,
} from './authApi'

export const authMeQueryKey = ['auth', 'me'] as const
export const accountStoriesQueryKey = ['account', 'stories'] as const
export const accountEventsQueryKey = ['account', 'events'] as const
export const adminMembersQueryKey = ['admin', 'members'] as const

const minecraftLinkKeys = [
  authMeQueryKey,
  accountStoriesQueryKey,
  accountEventsQueryKey,
  adminMembersQueryKey,
  ['players'],
]

const adminMemberKeys = [
  adminMembersQueryKey,
  ['admin', 'applications'],
  authMeQueryKey,
  ['players'],
]

export function cacheCurrentUser(
  queryClient: QueryClient,
  { user }: AuthMeResponse,
) {
  queryClient.setQueryData<AuthMeResponse>(authMeQueryKey, { user })
}

export function useCurrentUser() {
  return useQuery({
    queryKey: authMeQueryKey,
    queryFn: ({ signal }) => fetchCurrentUser(signal),
    staleTime: 60_000,
    retry: false,
  })
}

export function useLogout() {
  return useCacheMutation(
    logoutSession,
    [
      ['stories', 'list'],
      ['events', 'list'],
    ],
    (queryClient) => {
      cacheCurrentUser(queryClient, { user: null })
      for (const queryKey of [
        accountStoriesQueryKey,
        accountEventsQueryKey,
        ['account', 'applications'],
        adminMembersQueryKey,
        ['admin', 'applications'],
        ['stories', 'detail'],
        ['events', 'detail'],
      ]) {
        queryClient.removeQueries({ queryKey })
      }
    },
  )
}

export function useUpdateThemePreference() {
  return useMutation({ mutationFn: updateAccountPreferences })
}

export function useLinkMinecraftAccount() {
  return useCacheMutation(
    linkAccountMinecraft,
    minecraftLinkKeys,
    cacheCurrentUser,
  )
}

export function useUnlinkMinecraftAccount() {
  return useCacheMutation(
    unlinkAccountMinecraft,
    minecraftLinkKeys,
    cacheCurrentUser,
  )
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

export function useAdminMembers() {
  return useQuery({
    queryKey: adminMembersQueryKey,
    queryFn: ({ signal }) => fetchAdminMembers(signal),
  })
}

export function useCreateAdminMember() {
  return useCacheMutation(createAdminMember, adminMemberKeys)
}

export function useUpdateAdminMember() {
  return useCacheMutation(updateAdminMember, adminMemberKeys)
}
