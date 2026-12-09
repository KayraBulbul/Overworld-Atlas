import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { applicationNavigation } from '../applications/applicationsApi'
import { AuthContext } from '../auth/authContext'
import { renderWithQueryClient } from '../../test/renderWithQueryClient'
import { useAccessPreview } from './accessContext'
import { AccessPreviewProvider } from './AccessPreviewProvider'

function PreviewControls() {
  const { openJoinPreview, openLoginPreview } = useAccessPreview()

  return (
    <>
      <button type="button" onClick={() => openJoinPreview()}>
        Open application
      </button>
      <button
        type="button"
        onClick={() => openJoinPreview({ notice: 'no_account' })}
      >
        Open join no-account
      </button>
      <button type="button" onClick={() => openLoginPreview()}>
        Open login
      </button>
      <button
        type="button"
        onClick={() => openLoginPreview({ authError: 'no_account' })}
      >
        Open no-account error
      </button>
    </>
  )
}

describe('AccessPreviewProvider', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('validates and starts one-step Discord OAuth application submission', async () => {
    const user = userEvent.setup()
    const redirectSpy = vi
      .spyOn(applicationNavigation, 'redirectTo')
      .mockImplementation(() => {})
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          authorizeUrl: 'https://discord.com/oauth2/authorize?state=test-state',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    )

    renderWithQueryClient(
      <AccessPreviewProvider>
        <PreviewControls />
      </AccessPreviewProvider>,
    )

    const openButton = screen.getByRole('button', { name: 'Open application' })
    await user.click(openButton)

    const dialog = screen.getByRole('dialog', { name: 'Request passage' })
    expect(dialog).toBeInTheDocument()

    // Clicking inside the dialog's padded box must keep the dialog open.
    vi.spyOn(dialog, 'getBoundingClientRect').mockReturnValue({
      left: 100,
      top: 100,
      right: 500,
      bottom: 500,
      width: 400,
      height: 400,
      x: 100,
      y: 100,
      toJSON: () => ({}),
    })
    fireEvent.pointerDown(dialog, { clientX: 110, clientY: 110 })
    fireEvent.click(dialog, { clientX: 110, clientY: 110 })
    expect(dialog).toBeInTheDocument()

    await user.type(
      screen.getByLabelText('Minecraft Java username'),
      'PreviewPlayer',
    )
    await user.type(
      screen.getByLabelText(/Introduction or connection to the group/i),
      'Invited by Spizl to build a mountain railway.',
    )

    // Submitting without rules checkbox shows validation error below the rules checkbox and does not call API.
    const rulesCheckbox = screen.getByRole('checkbox', {
      name: /respect fellow players/i,
    })
    const submitButton = screen.getByRole('button', {
      name: 'Continue with Discord & submit',
    })
    await user.click(submitButton)
    const rulesError = screen.getByText(
      /You must agree to follow the server rules/i,
    )
    expect(rulesError).toBeInTheDocument()
    expect(
      rulesCheckbox.compareDocumentPosition(rulesError) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(
      rulesError.compareDocumentPosition(submitButton) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy()
    expect(fetchSpy).not.toHaveBeenCalled()

    await user.click(rulesCheckbox)
    await user.click(submitButton)

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/applications/start',
        expect.objectContaining({
          method: 'POST',
          body: JSON.stringify({
            minecraftUsername: 'PreviewPlayer',
            introduction: 'Invited by Spizl to build a mountain railway.',
            rulesAccepted: true,
          }),
        }),
      )
      expect(redirectSpy).toHaveBeenCalledWith(
        'https://discord.com/oauth2/authorize?state=test-state',
      )
    })

    await user.keyboard('{Escape}')
    expect(
      screen.queryByRole('dialog', { name: 'Request passage' }),
    ).not.toBeInTheDocument()
    expect(openButton).toHaveFocus()
  })

  it('shows a contextual banner when opened after login finds no account', async () => {
    const user = userEvent.setup()

    renderWithQueryClient(
      <AccessPreviewProvider>
        <PreviewControls />
      </AccessPreviewProvider>,
    )

    await user.click(
      screen.getByRole('button', { name: 'Open join no-account' }),
    )

    expect(
      screen.getByText('No community account found for that Discord user'),
    ).toBeInTheDocument()
  })

  it('submits directly for a signed-in applicant without repeating OAuth', async () => {
    const user = userEvent.setup()
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockImplementation((input, init) => {
        const url = typeof input === 'string' ? input : input.toString()
        if (url.endsWith('/account/applications')) {
          return Promise.resolve(
            new Response(JSON.stringify({ latest: null, applications: [] }), {
              status: 200,
              headers: { 'Content-Type': 'application/json' },
            }),
          )
        }
        if (url.endsWith('/applications') && init?.method === 'POST') {
          return Promise.resolve(
            new Response(
              JSON.stringify({
                application: {
                  applicationId: 'app-1',
                  minecraftUsername: 'ReapplyMC',
                  minecraftUuid: null,
                  introduction: 'Updated application with friend reference.',
                  rulesAcceptedAt: '2026-12-09T12:00:00Z',
                  status: 'pending',
                  decisionReason: null,
                  reviewedAt: null,
                  createdAt: '2026-12-09T12:00:00Z',
                  updatedAt: '2026-12-09T12:00:00Z',
                },
              }),
              { status: 201, headers: { 'Content-Type': 'application/json' } },
            ),
          )
        }
        return Promise.resolve(new Response(null, { status: 204 }))
      })

    renderWithQueryClient(
      <AuthContext
        value={{
          user: {
            userId: 'u-app',
            discordId: '999999999999999999',
            discordUsername: 'reapply_dc',
            discordGlobalName: 'Reapply',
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
        <AccessPreviewProvider>
          <PreviewControls />
        </AccessPreviewProvider>
      </AuthContext>,
    )

    await user.click(screen.getByRole('button', { name: 'Open application' }))

    await waitFor(() => {
      expect(
        screen.getByRole('button', { name: 'Submit application' }),
      ).toBeInTheDocument()
    })

    await user.type(
      screen.getByLabelText('Minecraft Java username'),
      'ReapplyMC',
    )
    await user.type(
      screen.getByLabelText(/Introduction or connection to the group/i),
      'Updated application with friend reference.',
    )
    await user.click(
      screen.getByRole('checkbox', { name: /respect fellow players/i }),
    )
    await user.click(screen.getByRole('button', { name: 'Submit application' }))

    await waitFor(() => {
      expect(fetchSpy).toHaveBeenCalledWith(
        '/api/v1/applications',
        expect.objectContaining({
          method: 'POST',
        }),
      )
    })
    expect(screen.getByText('Application received')).toBeInTheDocument()
  })

  it('opens a separate login preview without application fields', async () => {
    const user = userEvent.setup()

    renderWithQueryClient(
      <AccessPreviewProvider>
        <PreviewControls />
      </AccessPreviewProvider>,
    )

    await user.click(screen.getByRole('button', { name: 'Open login' }))

    expect(
      screen.getByRole('dialog', { name: 'Log in as a returning member' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'Log In with Discord' }),
    ).toHaveAttribute('href', '/api/v1/auth/discord/login?next=%2Faccount')
    expect(
      screen.queryByLabelText('Minecraft Java username'),
    ).not.toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Close login dialog' }))
    await user.click(
      screen.getByRole('button', { name: 'Open no-account error' }),
    )

    expect(
      screen.getByText('No community account found for that Discord user'),
    ).toBeInTheDocument()
    await user.click(
      screen.getByRole('button', { name: 'Open Join / Request Access' }),
    )
    expect(
      screen.getByRole('dialog', { name: 'Request passage' }),
    ).toBeInTheDocument()
  })
})
