import { useCallback, useMemo, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { AuthContext } from './authContext'
import {
  cacheCurrentUser,
  useCurrentUser,
  useUpdateThemePreference,
} from './useAuth'
import type { Theme } from '../theme/themeContext'

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const { data, isPending: isLoading, isError } = useCurrentUser()
  const { mutate: mutateTheme } = useUpdateThemePreference()
  const user = data?.user ?? null

  const persistThemePreference = useCallback(
    (theme: Theme) => {
      if (user) {
        // Per-call callbacks only fire for the latest mutate(), so stale
        // responses from rapid theme toggles are ignored.
        mutateTheme(theme, {
          onSuccess: (saved) => cacheCurrentUser(queryClient, saved),
        })
      }
    },
    [user, mutateTheme, queryClient],
  )

  const value = useMemo(
    () => ({ user, isLoading, isError, persistThemePreference }),
    [user, isLoading, isError, persistThemePreference],
  )

  return <AuthContext value={value}>{children}</AuthContext>
}
