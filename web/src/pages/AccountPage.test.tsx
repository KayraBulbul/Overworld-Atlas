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

  it('renders identity, drafts, theme controls, and admin queue shortcut for admins', async () => {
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
      if (url.endsWith('/account/screenshots')) {
        return Promise.resolve(
          new Response(JSON.stringify({ screenshots: [] }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
      }
      if (url.includes('/admin/applications')) {
        return Promise.resolve(
          new Response(JSON.stringify({ applications: [], pendingCount: 3 }), {
            status: 200,
            headers: { 'Content-Type': 'application/json' },
          }),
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

    await waitFor(() => {
      expect(
        screen.getByRole('link', { name: 'Open Admin Queue (3)' }),
      ).toHaveAttribute('href', '/admin')
    })

    await user.click(screen.getByRole('button', { name: 'Dark charcoal' }))
    expect(persistTheme).toHaveBeenCalledWith('dark')
  })

  it('allows an unlinked member to link their Minecraft account from the account card', async () => {
    const user = userEvent.setup()
    const unlinkedMember: AuthUser = {
      userId: '00000000-0000-0000-0000-000000000002',
      discordId: '222222222222222222',
      discordUsername: 'moss_dc',
      discordGlobalName: 'Moss',
      discordAvatarUrl: null,
      role: 'member',
      themePreference: null,
      player: null,
      canAuthor: false,
    }

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation((input, init) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url.endsWith('/account/minecraft') && init?.method === 'POST') {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                user: {
                  ...unlinkedMember,
                  player: {
                    playerId: '00000000-0000-0000-0000-000000000202',
                    minecraftId: '10000000-0000-0000-0000-000000000202',
                    username: 'MossByte',
                  },
                  canAuthor: true,
                },
              }),
              {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
              },
            ),
          )
        }
        if (url.endsWith('/account/stories')) {
          return Promise.resolve(
            new Response(JSON.stringify({ stories: [] }), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            }),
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
        return Promise.resolve(new Response(null, { status: 204 }))
      })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/account']}>
        <AuthContext
          value={{
            user: unlinkedMember,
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

    await user.click(
      screen.getByRole('button', { name: 'Link Minecraft account' }),
    )

    await user.type(
      screen.getByLabelText('Minecraft Java username'),
      'MossByte',
    )
    await user.click(screen.getByRole('button', { name: 'Link account' }))

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/account/minecraft',
        expect.objectContaining({
          method: 'POST',
          body: JSON.stringify({ minecraftUsername: 'MossByte' }),
        }),
      )
    })
  })

  it('allows a linked member to unlink their Minecraft account', async () => {
    const user = userEvent.setup()
    const linkedMember: AuthUser = {
      ...adminUser,
      role: 'member',
    }

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation((input, init) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url.endsWith('/account/minecraft') && init?.method === 'DELETE') {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                user: {
                  ...linkedMember,
                  player: null,
                  canAuthor: false,
                },
              }),
              {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
              },
            ),
          )
        }
        if (url.endsWith('/account/stories')) {
          return Promise.resolve(
            new Response(JSON.stringify({ stories: [] }), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            }),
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
        return Promise.resolve(new Response(null, { status: 204 }))
      })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/account']}>
        <AuthContext
          value={{
            user: linkedMember,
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

    await user.click(screen.getByRole('button', { name: 'Unlink' }))

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/account/minecraft',
        expect.objectContaining({
          method: 'DELETE',
        }),
      )
    })
  })

  it('shows focused application status and hides self-linking and authoring cards for applicants', async () => {
    const user = userEvent.setup()
    const applicantUser: AuthUser = {
      userId: '00000000-0000-0000-0000-000000000003',
      discordId: '333333333333333333',
      discordUsername: 'lantern_dc',
      discordGlobalName: 'Lantern',
      discordAvatarUrl: null,
      role: 'applicant',
      themePreference: null,
      player: null,
      canAuthor: false,
    }

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation((input, init) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url.endsWith('/account/applications')) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                latest: {
                  applicationId: 'app-123',
                  minecraftUsername: 'LanternLad',
                  minecraftUuid: '10000000-0000-0000-0000-000000000303',
                  introduction: 'Friend of Spizl building a harbour.',
                  rulesAcceptedAt: '2026-12-09T12:00:00Z',
                  status: 'pending',
                  decisionReason: null,
                  reviewedAt: null,
                  createdAt: '2026-12-09T12:00:00Z',
                  updatedAt: '2026-12-09T12:00:00Z',
                },
                applications: [],
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
          )
        }
        if (
          url.endsWith('/account/applications/app-123/withdraw') &&
          init?.method === 'POST'
        ) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                application: {
                  applicationId: 'app-123',
                  minecraftUsername: 'LanternLad',
                  minecraftUuid: '10000000-0000-0000-0000-000000000303',
                  introduction: 'Friend of Spizl building a harbour.',
                  rulesAcceptedAt: '2026-12-09T12:00:00Z',
                  status: 'withdrawn',
                  decisionReason: null,
                  reviewedAt: null,
                  createdAt: '2026-12-09T12:00:00Z',
                  updatedAt: '2026-12-09T12:10:00Z',
                },
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
          )
        }
        return Promise.resolve(new Response(null, { status: 204 }))
      })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/account?applicationNotice=submitted']}>
        <AuthContext
          value={{
            user: applicantUser,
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
      screen.getByText(/Your whitelist application has been submitted/i),
    ).toBeInTheDocument()

    await waitFor(() => {
      expect(screen.getByText('LanternLad')).toBeInTheDocument()
    })
    expect(screen.getByText('Pending review')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Link Minecraft account' }),
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole('heading', { name: 'My stories' }),
    ).not.toBeInTheDocument()

    await user.click(
      screen.getByRole('button', { name: 'Withdraw application' }),
    )
    const confirmDialog = screen.getByRole('dialog', {
      name: 'Withdraw application?',
    })
    expect(confirmDialog).toBeInTheDocument()

    const confirmButtons = screen.getAllByRole('button', {
      name: 'Withdraw application',
    })
    await user.click(confirmButtons[confirmButtons.length - 1])

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/account/applications/app-123/withdraw',
        expect.objectContaining({ method: 'POST' }),
      )
    })
  })
})
