import { createContext, use } from 'react'
import type { AuthUser } from './authApi'
import type { Theme } from '../theme/themeContext'

export type AuthContextValue = {
  user: AuthUser | null
  isLoading: boolean
  isError: boolean
  persistThemePreference: (theme: Theme) => void
}

export const defaultAuthContext: AuthContextValue = {
  user: null,
  isLoading: false,
  isError: false,
  persistThemePreference: () => {},
}

export const AuthContext = createContext<AuthContextValue>(defaultAuthContext)

export function useAuth() {
  return use(AuthContext)
}
