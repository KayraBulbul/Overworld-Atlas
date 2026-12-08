import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { useAuth } from '../auth/authContext'
import { ThemeContext } from './themeContext'
import type { Theme } from './themeContext'

const storageKey = 'theme'
const themeColors: Record<Theme, string> = {
  light: '#e8dfd0',
  dark: '#1c1d1d',
}

function resolveInitialTheme(): Theme {
  try {
    const stored = window.localStorage.getItem(storageKey)
    if (stored === 'light' || stored === 'dark') {
      return stored
    }
  } catch {
    // Ignore unavailable storage (private browsing / restricted iframes).
  }

  if (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-color-scheme: dark)').matches
  ) {
    return 'dark'
  }

  return 'light'
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const { user, persistThemePreference } = useAuth()
  const [theme, setThemeState] = useState<Theme>(resolveInitialTheme)
  const lastSyncedPref = useRef<string | null>(null)

  const syncedKey =
    user && user.themePreference
      ? `${user.userId}:${user.themePreference}`
      : null

  useEffect(() => {
    if (!syncedKey || !user?.themePreference) {
      return
    }
    if (lastSyncedPref.current === syncedKey) {
      return
    }
    lastSyncedPref.current = syncedKey
    try {
      window.localStorage.setItem(storageKey, user.themePreference)
    } catch {
      // Ignore storage write errors.
    }
    setThemeState(user.themePreference)
  }, [syncedKey, user])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute('content', themeColors[theme])
  }, [theme])

  function setTheme(nextTheme: Theme) {
    if (user) {
      lastSyncedPref.current = `${user.userId}:${nextTheme}`
    }
    try {
      window.localStorage.setItem(storageKey, nextTheme)
    } catch {
      // Ignore storage write errors.
    }
    setThemeState(nextTheme)
    persistThemePreference(nextTheme)
  }

  return (
    <ThemeContext
      value={{
        theme,
        setTheme,
        toggleTheme: () => {
          setTheme(theme === 'light' ? 'dark' : 'light')
        },
      }}
    >
      {children}
    </ThemeContext>
  )
}
