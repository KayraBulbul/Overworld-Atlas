import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { MapPage } from './MapPage'
import { ScreenshotsPage } from './ScreenshotsPage'

function renderPage(page: React.ReactNode) {
  return render(<MemoryRouter>{page}</MemoryRouter>)
}

describe('public preview pages', () => {
  it('keeps the map as a secure static preview', () => {
    const { container } = renderPage(<MapPage />)

    expect(screen.getByText('Secure integration pending')).toBeInTheDocument()
    expect(container.querySelector('iframe')).not.toBeInTheDocument()
  })

  it('shows the complete screenshot fixture gallery', () => {
    renderPage(<ScreenshotsPage />)

    expect(screen.getAllByTestId('screenshot-entry')).toHaveLength(6)
  })
})
