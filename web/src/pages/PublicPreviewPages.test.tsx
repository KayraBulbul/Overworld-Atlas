import { act, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { siteContent } from '../content/siteContent'
import { MapPage } from './MapPage'
import { ScreenshotsPage } from './ScreenshotsPage'

function renderPage(page: React.ReactNode) {
  return render(<MemoryRouter>{page}</MemoryRouter>)
}

describe('public preview pages', () => {
  it('keeps the map as a secure static preview when unconfigured or HTTP-only', () => {
    const { container } = renderPage(<MapPage blueMapUrl="" />)

    expect(screen.getByText('Secure integration pending')).toBeInTheDocument()
    expect(container.querySelector('iframe')).not.toBeInTheDocument()
  })

  it('embeds the live HTTPS BlueMap iframe and clears loading status on load', () => {
    const { container } = renderPage(
      <MapPage blueMapUrl="https://map.overworldatlas.example/" />,
    )

    const expectedUrl = `https://map.overworldatlas.example/${siteContent.server.blueMapFullHash}`
    const iframe = container.querySelector('iframe')
    expect(iframe).toBeInTheDocument()
    expect(iframe).toHaveAttribute('src', expectedUrl)
    expect(iframe).toHaveAttribute(
      'sandbox',
      'allow-scripts allow-same-origin allow-popups',
    )
    expect(
      screen.getByRole('link', { name: /open full map/i }),
    ).toHaveAttribute('href', expectedUrl)
    expect(screen.getByText('Loading live world map...')).toBeInTheDocument()
    expect(document.querySelector('.map-window-title')).toHaveTextContent(
      'Live BlueMap',
    )

    fireEvent.load(iframe!)
    expect(
      screen.queryByText('Loading live world map...'),
    ).not.toBeInTheDocument()
  })

  it('shows a non-blocking slow-load notice if the map iframe takes too long', () => {
    vi.useFakeTimers()
    try {
      renderPage(<MapPage blueMapUrl="https://map.overworldatlas.example/" />)

      act(() => {
        vi.advanceTimersByTime(12_000)
      })

      expect(screen.getByText(/taking longer than usual/i)).toBeInTheDocument()
      expect(
        screen.getByRole('link', { name: /open in new tab/i }),
      ).toHaveAttribute(
        'href',
        `https://map.overworldatlas.example/${siteContent.server.blueMapFullHash}`,
      )
    } finally {
      vi.useRealTimers()
    }
  })

  it('shows the complete screenshot fixture gallery', () => {
    renderPage(<ScreenshotsPage />)

    expect(screen.getAllByTestId('screenshot-entry')).toHaveLength(6)
  })
})
