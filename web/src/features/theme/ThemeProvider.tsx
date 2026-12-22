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

  return window.matchMedia?.('(prefers-color-scheme: dark)').matches
    ? 'dark'
    : 'light'
}

function storeTheme(theme: Theme) {
  try {
    window.localStorage.setItem(storageKey, theme)
  } catch {
    // Ignore storage write errors.
  }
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
    if (!user?.themePreference || lastSyncedPref.current === syncedKey) {
      return
    }
    lastSyncedPref.current = syncedKey
    storeTheme(user.themePreference)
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
    storeTheme(nextTheme)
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
