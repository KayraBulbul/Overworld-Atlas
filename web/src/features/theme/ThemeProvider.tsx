import { useEffect, useState } from 'react'
import type { ReactNode } from 'react'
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
  const [theme, setTheme] = useState<Theme>(resolveInitialTheme)

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    document.documentElement.style.colorScheme = theme
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute('content', themeColors[theme])
  }, [theme])

  return (
    <ThemeContext
      value={{
        theme,
        toggleTheme: () => {
          const nextTheme = theme === 'light' ? 'dark' : 'light'
          try {
            window.localStorage.setItem(storageKey, nextTheme)
          } catch {
            // Ignore storage write errors.
          }
          setTheme(nextTheme)
        },
      }}
    >
      {children}
    </ThemeContext>
  )
}
