import { useCallback, type ReactNode } from 'react'
import { AuthContext } from './authContext'
import { useCurrentUser, useUpdateThemePreference } from './useAuth'
import type { Theme } from '../theme/themeContext'

export function AuthProvider({ children }: { children: ReactNode }) {
  const meQuery = useCurrentUser()
  const updateThemeMutation = useUpdateThemePreference()
  const user = meQuery.data?.user ?? null

  const persistThemePreference = useCallback(
    (theme: Theme) => {
      if (!user) {
        return
      }
      updateThemeMutation.mutate(theme)
    },
    [user, updateThemeMutation],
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
