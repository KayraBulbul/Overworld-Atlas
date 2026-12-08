import { useCallback, useRef, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import type { AuthMeResponse } from './authApi'
import { AuthContext } from './authContext'
import {
  authMeQueryKey,
  useCurrentUser,
  useUpdateThemePreference,
} from './useAuth'
import type { Theme } from '../theme/themeContext'

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const meQuery = useCurrentUser()
  const { mutate: mutateTheme } = useUpdateThemePreference()
  const themeSeqRef = useRef(0)
  const user = meQuery.data?.user ?? null

  const persistThemePreference = useCallback(
    (theme: Theme) => {
      if (!user) {
        return
      }
      const seq = ++themeSeqRef.current
      mutateTheme(theme, {
        onSuccess: (data) => {
          // Ignore stale out-of-order responses from rapid theme toggles.
          if (seq !== themeSeqRef.current) {
            return
          }
          queryClient.setQueryData<AuthMeResponse>(authMeQueryKey, {
            user: data.user,
          })
        },
      })
    },
    [user, mutateTheme, queryClient],
  )

  return (
    <AuthContext
      value={{
        user,
        isLoading: meQuery.isPending,
        isError: meQuery.isError,
        persistThemePreference,
      }}
    >
      {children}
    </AuthContext>
  )
}
