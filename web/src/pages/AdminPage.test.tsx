import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AuthUser } from '../features/auth/authApi'
import { AuthContext } from '../features/auth/authContext'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { AdminPage } from './AdminPage'

const adminUser: AuthUser = {
  userId: '00000000-0000-0000-0000-000000000001',
  discordId: '111111111111111111',
  discordUsername: 'spizl_dc',
  discordGlobalName: 'Spizl',
  discordAvatarUrl: null,
  role: 'admin',
  themePreference: 'light',
  player: {
    playerId: '00000000-0000-0000-0000-000000000101',
    minecraftId: '10000000-0000-0000-0000-000000000101',
    username: 'Spizl',
  },
  canAuthor: true,
}

const memberUser: AuthUser = {
  ...adminUser,
  userId: '00000000-0000-0000-0000-000000000002',
  role: 'member',
}

const samplePendingApplication = {
  applicationId: 'app-001',
  applicant: {
    userId: 'u-app-1',
    discordId: '555555555555555555',
    discordUsername: 'stonelark_dc',
    discordGlobalName: 'StoneLark',
    discordAvatarUrl: null,
    role: 'applicant',
  },
  minecraftUsername: 'StoneLark',
  minecraftUuid: '10000000-0000-0000-0000-000000000555',
  introduction: 'Excited to build a canal system.',
  rulesAcceptedAt: '2026-12-09T12:00:00Z',
  status: 'pending',
  decisionReason: null,
  adminNote: null,
  reviewer: null,
  reviewedAt: null,
  createdAt: '2026-12-09T12:00:00Z',
  updatedAt: '2026-12-09T12:00:00Z',
}

describe('AdminPage', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('blocks non-admin members with an access restricted notice', () => {
    renderWithQueryClient(
      <MemoryRouter initialEntries={['/admin']}>
        <AuthContext
          value={{
            user: memberUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <AdminPage />
        </AuthContext>
      </MemoryRouter>,
    )

    expect(
      screen.getByRole('heading', { name: 'Admin permissions required' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'Back to Account' }),
    ).toHaveAttribute('href', '/account')
  })

  it('renders pending applications, copies whitelist command, approves, and switches to Members section', async () => {
    const user = userEvent.setup()
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation((input, init) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url.includes('/admin/applications?status=pending')) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                pendingCount: 1,
                applications: [samplePendingApplication],
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
          )
        }
        if (
          url.endsWith('/admin/applications/app-001/approve') &&
          init?.method === 'POST'
        ) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                application: {
                  ...samplePendingApplication,
                  status: 'approved',
                },
                member: {
                  ...memberUser,
                  userId: 'u-app-1',
                },
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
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
      <MemoryRouter initialEntries={['/admin']}>
        <AuthContext
          value={{
            user: adminUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <Routes>
            <Route path="/admin" element={<AdminPage />} />
          </Routes>
        </AuthContext>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByText('/whitelist add StoneLark')).toBeInTheDocument()
    })

    await user.click(screen.getByRole('button', { name: 'Copy command' }))
    expect(writeText).toHaveBeenCalledWith('/whitelist add StoneLark')

    await user.click(screen.getByRole('button', { name: 'Approve & link' }))
    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/admin/applications/app-001/approve',
        expect.objectContaining({ method: 'POST' }),
      )
    })

    await user.click(
      screen.getByRole('button', { name: /Members & Minecraft links/i }),
    )
    await waitFor(() => {
      expect(
        screen.getByRole('heading', { name: 'Members & Minecraft links' }),
      ).toBeInTheDocument()
    })
  })

  it('requires confirmation before denying an application and displays API errors', async () => {
    const user = userEvent.setup()

    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation((input, init) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url.includes('/admin/applications?status=pending')) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                pendingCount: 1,
                applications: [samplePendingApplication],
              }),
              { status: 200, headers: { 'Content-Type': 'application/json' } },
            ),
          )
        }
        if (
          url.endsWith('/admin/applications/app-001/deny') &&
          init?.method === 'POST'
        ) {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                error: {
                  code: 'application_not_pending',
                  message: 'This application has already been processed.',
                },
              }),
              { status: 409, headers: { 'Content-Type': 'application/json' } },
            ),
          )
        }
        return Promise.resolve(new Response(null, { status: 204 }))
      })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/admin']}>
        <AuthContext
          value={{
            user: adminUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <Routes>
            <Route path="/admin" element={<AdminPage />} />
          </Routes>
        </AuthContext>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Deny' })).toBeInTheDocument()
    })

    // Clicking Deny opens confirmation dialog and does NOT call API yet.
    await user.click(screen.getByRole('button', { name: 'Deny' }))
    expect(
      screen.getByRole('dialog', {
        name: "Deny StoneLark's application?",
      }),
    ).toBeInTheDocument()
    expect(fetchSpy).not.toHaveBeenCalledWith(
      '/api/v1/admin/applications/app-001/deny',
      expect.anything(),
    )

    // Confirming calls the deny endpoint and displays any API error inline.
    await user.click(screen.getByRole('button', { name: 'Deny application' }))
    await waitFor(() => {
      expect(
        screen.getByText('This application has already been processed.'),
      ).toBeInTheDocument()
    })
  })

  it('shows an error notice when loading the applications list fails', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          error: { code: 'internal_error', message: 'Database unavailable' },
        }),
        { status: 500, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/admin']}>
        <AuthContext
          value={{
            user: adminUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <Routes>
            <Route path="/admin" element={<AdminPage />} />
          </Routes>
        </AuthContext>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(
        screen.getByText('Unable to load whitelist applications right now.'),
      ).toBeInTheDocument()
    })
  })
})
