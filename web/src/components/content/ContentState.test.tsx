import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { ContentState } from './ContentState'

describe('ContentState', () => {
  it('announces loading without reporting an error', () => {
    render(
      <ContentState
        kind="loading"
        title="Reading the archive"
        message="The latest entries are on their way."
      />,
    )

    expect(screen.getByRole('status')).toHaveAttribute('aria-busy', 'true')
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('announces an error and supports a retry action', async () => {
    const user = userEvent.setup()
    const onRetry = vi.fn()

    render(
      <ContentState
        kind="error"
        title="The archive could not be opened"
        message="Try the request again."
        actionLabel="Try again"
        onAction={onRetry}
      />,
    )

    expect(screen.getByRole('alert')).toHaveTextContent(
      'The archive could not be opened',
    )
    await user.click(screen.getByRole('button', { name: 'Try again' }))
    expect(onRetry).toHaveBeenCalledOnce()
  })
})
