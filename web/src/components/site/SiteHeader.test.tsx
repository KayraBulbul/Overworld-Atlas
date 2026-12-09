import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import brandLogo from '../../assets/branding/goon-squad-logo.webp'
import { AccessPreviewProvider } from '../../features/access/AccessPreviewProvider'
import { AuthContext } from '../../features/auth/authContext'
import { ThemeProvider } from '../../features/theme/ThemeProvider'
import { renderWithQueryClient } from '../../test/renderWithQueryClient'
import { SiteHeader } from './SiteHeader'

describe('SiteHeader', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('links every content destination to its full page', () => {
    renderWithQueryClient(
      <MemoryRouter>
        <ThemeProvider>
          <AccessPreviewProvider>
            <SiteHeader />
          </AccessPreviewProvider>
        </ThemeProvider>
      </MemoryRouter>,
    )

    expect(
      screen.getByRole('img', { name: 'Overworld Atlas' }),
    ).toHaveAttribute('src', brandLogo)

    const destinations = [
      { label: 'Home', href: '/' },
      { label: 'Players', href: '/players' },
      { label: 'Map', href: '/map' },
      { label: 'Stories', href: '/stories' },
      { label: 'Events', href: '/events' },
      { label: 'Screenshots', href: '/screenshots' },
    ]

    expect(
      within(screen.getByRole('navigation', { name: 'Primary navigation' }))
        .getAllByRole('link')
        .map((link) => link.textContent),
    ).toEqual(destinations.map(({ label }) => label))

    for (const destination of destinations) {
      expect(
        screen.getByRole('link', { name: destination.label }),
      ).toHaveAttribute('href', destination.href)
    }

    expect(screen.getByRole('link', { name: 'Home' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    expect(screen.getByRole('link', { name: 'Players' })).not.toHaveAttribute(
      'aria-current',
    )
    expect(screen.getByRole('button', { name: 'Join' })).toBeEnabled()
    expect(screen.getByRole('button', { name: 'Log In' })).toBeEnabled()
  })

  it('marks a section route active without leaving Home selected', () => {
    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/bridge-beneath-the-fog']}>
        <ThemeProvider>
          <AccessPreviewProvider>
            <SiteHeader />
          </AccessPreviewProvider>
        </ThemeProvider>
      </MemoryRouter>,
    )

    expect(screen.getByRole('link', { name: 'Stories' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    expect(screen.getByRole('link', { name: 'Home' })).not.toHaveAttribute(
      'aria-current',
    )
  })

  it('keeps login and join as separate intents', async () => {
    const user = userEvent.setup()

    renderWithQueryClient(
      <MemoryRouter>
        <ThemeProvider>
          <AccessPreviewProvider>
            <SiteHeader />
          </AccessPreviewProvider>
        </ThemeProvider>
      </MemoryRouter>,
    )

    await user.click(screen.getByRole('button', { name: 'Log In' }))
    expect(
      screen.getByRole('dialog', { name: 'Log in as a returning member' }),
    ).toBeInTheDocument()
    expect(
      screen.queryByLabelText('Minecraft Java username'),
    ).not.toBeInTheDocument()
  })

  it('opens and dismisses the compact navigation accessibly', async () => {
    const user = userEvent.setup()

    renderWithQueryClient(
      <MemoryRouter>
        <ThemeProvider>
          <AccessPreviewProvider>
            <SiteHeader />
          </AccessPreviewProvider>
        </ThemeProvider>
      </MemoryRouter>,
    )

    const menuButton = screen.getByRole('button', {
      name: 'Open navigation menu',
    })
    const navigation = screen.getByRole('navigation', {
      name: 'Primary navigation',
    })

    await user.click(menuButton)
    expect(menuButton).toHaveAttribute('aria-expanded', 'true')
    expect(navigation).toHaveAttribute('data-open', 'true')

    await user.keyboard('{Escape}')
    expect(menuButton).toHaveAttribute('aria-expanded', 'false')
    expect(menuButton).toHaveFocus()
  })

  it('hides Join and shows Admin link with pending badge for admins', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ applications: [], pendingCount: 2 }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    )

    renderWithQueryClient(
      <MemoryRouter>
        <AuthContext
          value={{
            user: {
              userId: 'u1',
              discordId: '123456789012345678',
              discordUsername: 'spizl',
              discordGlobalName: 'Spizl',
              discordAvatarUrl: null,
              role: 'admin',
              themePreference: null,
              player: {
                playerId: 'p1',
                minecraftId: '10000000-0000-0000-0000-000000000001',
                username: 'Spizl',
              },
              canAuthor: true,
            },
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <ThemeProvider>
            <AccessPreviewProvider>
              <SiteHeader />
            </AccessPreviewProvider>
          </ThemeProvider>
        </AuthContext>
      </MemoryRouter>,
    )

    expect(
      screen.queryByRole('button', { name: 'Log In' }),
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Join' }),
    ).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: /Spizl/i })).toHaveAttribute(
      'href',
      '/account',
    )
    expect(screen.getByRole('link', { name: /Admin/i })).toHaveAttribute(
      'href',
      '/admin',
    )

    await waitFor(() => {
      expect(
        screen.getByRole('link', { name: /Admin\s*2 pending applications/i }),
      ).toHaveAttribute('href', '/admin')
    })
  })

  it('shows Application status link in nav for signed-in applicants', () => {
    renderWithQueryClient(
      <MemoryRouter>
        <AuthContext
          value={{
            user: {
              userId: 'u-app',
              discordId: '999999999999999999',
              discordUsername: 'newcomer',
              discordGlobalName: 'Newcomer',
              discordAvatarUrl: null,
              role: 'applicant',
              themePreference: null,
              player: null,
              canAuthor: false,
            },
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <ThemeProvider>
            <AccessPreviewProvider>
              <SiteHeader />
            </AccessPreviewProvider>
          </ThemeProvider>
        </AuthContext>
      </MemoryRouter>,
    )

    expect(
      screen.getByRole('link', { name: 'Application status' }),
    ).toHaveAttribute('href', '/account')
    expect(
      screen.queryByRole('link', { name: /Admin/i }),
    ).not.toBeInTheDocument()
  })
})
