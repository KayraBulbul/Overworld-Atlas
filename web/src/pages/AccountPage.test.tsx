import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { AccessPreviewProvider } from '../features/access/AccessPreviewProvider'
import type { AuthUser } from '../features/auth/authApi'
import { AuthContext } from '../features/auth/authContext'
import { ThemeProvider } from '../features/theme/ThemeProvider'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { AccountPage } from './AccountPage'

const adminUser: AuthUser = {
  userId: '00000000-0000-0000-0000-000000000001',
  discordId: '111111111111111111',
  discordUsername: 'spizl_dc',
  discordGlobalName: 'Spizl',
  discordAvatarUrl:
    'https://cdn.discordapp.com/avatars/111111111111111111/abc.png?size=128',
  role: 'admin',
  themePreference: 'light',
  player: {
    playerId: '00000000-0000-0000-0000-000000000101',
    minecraftId: '10000000-0000-0000-0000-000000000101',
    username: 'Spizl',
  },
  canAuthor: true,
}

describe('AccountPage', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('shows a Discord sign-in prompt when unauthenticated', () => {
    renderWithQueryClient(
      <MemoryRouter initialEntries={['/account']}>
        <AuthContext
          value={{
            user: null,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <ThemeProvider>
            <AccessPreviewProvider>
              <AccountPage />
            </AccessPreviewProvider>
          </ThemeProvider>
        </AuthContext>
      </MemoryRouter>,
    )

    expect(
      screen.getByRole('link', { name: 'Log In with Discord' }),
    ).toHaveAttribute('href', '/api/v1/auth/discord/login?next=%2Faccount')
  })

  it('renders identity, drafts, theme controls, and admin member linking panel for admins', async () => {
    const user = userEvent.setup()
    const persistTheme = vi.fn()

    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = typeof input === 'string' ? input : input.toString()
      if (url.endsWith('/account/stories')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              stories: [
                {
                  slug: 'secret-tunnel',
                  title: 'Secret Tunnel Draft',
                  excerpt: 'Draft notes',
                  author: {
                    minecraftId: adminUser.player!.minecraftId,
                    username: 'Spizl',
                  },
                  publishedAt: null,
                  isPublished: false,
                  updatedAt: '2026-12-08T10:00:00Z',
                },
              ],
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      if (url.endsWith('/account/events')) {
        return Promise.resolve(
          new Response(JSON.stringify({ events: [] }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
      }
      if (url.endsWith('/admin/members')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              members: [adminUser],
              players: [
                {
                  playerId: adminUser.player!.playerId,
                  minecraftId: adminUser.player!.minecraftId,
                  username: 'Spizl',
                  linkedUserId: adminUser.userId,
                },
              ],
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      return Promise.resolve(new Response(null, { status: 204 }))
    })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/account']}>
        <AuthContext
          value={{
            user: adminUser,
            isLoading: false,
            isError: false,
            persistThemePreference: persistTheme,
          }}
        >
          <ThemeProvider>
            <AccessPreviewProvider>
              <Routes>
                <Route path="/account" element={<AccountPage />} />
                <Route path="/" element={<p>Home</p>} />
              </Routes>
            </AccessPreviewProvider>
          </ThemeProvider>
        </AuthContext>
      </MemoryRouter>,
    )

    expect(
      screen.getByRole('heading', { name: 'Spizl', level: 2 }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('img', { name: 'Spizl Discord avatar' }),
    ).toHaveAttribute('src', adminUser.discordAvatarUrl)

    await waitFor(() => {
      expect(
        screen.getByRole('link', { name: 'Secret Tunnel Draft' }),
      ).toBeInTheDocument()
    })
    expect(screen.getByText('Draft')).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'Members & Minecraft links' }),
    ).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Dark charcoal' }))
    expect(persistTheme).toHaveBeenCalledWith('dark')
  })
})
