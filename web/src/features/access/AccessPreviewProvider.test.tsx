import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { useAccessPreview } from './accessContext'
import { AccessPreviewProvider } from './AccessPreviewProvider'

function PreviewControls() {
  const { openJoinPreview, openLoginPreview } = useAccessPreview()

  return (
    <>
      <button type="button" onClick={openJoinPreview}>
        Open application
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
  it('shows a fillable application preview with submission disabled', async () => {
    const user = userEvent.setup()

    render(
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
    expect(screen.getByLabelText('Minecraft Java username')).toHaveValue(
      'PreviewPlayer',
    )
    expect(
      screen.getByRole('button', { name: 'Continue with Discord' }),
    ).toBeDisabled()
    expect(
      screen.getByRole('button', { name: 'Submit application' }),
    ).toBeDisabled()

    await user.keyboard('{Escape}')
    expect(
      screen.queryByRole('dialog', { name: 'Request passage' }),
    ).not.toBeInTheDocument()
    expect(openButton).toHaveFocus()
  })

  it('opens a separate login preview without application fields', async () => {
    const user = userEvent.setup()

    render(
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
  })

  it('shows a clear notice and join shortcut when Discord login finds no account', async () => {
    const user = userEvent.setup()

    render(
      <AccessPreviewProvider>
        <PreviewControls />
      </AccessPreviewProvider>,
    )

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
