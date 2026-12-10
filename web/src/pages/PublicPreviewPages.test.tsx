import { act, fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'
import { siteContent } from '../content/siteContent'
import { MapPage } from './MapPage'

function renderPage(page: React.ReactNode, initialEntries = ['/map']) {
  return render(
    <MemoryRouter initialEntries={initialEntries}>{page}</MemoryRouter>,
  )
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

  it('focuses BlueMap on query coordinates when x and z params are provided', () => {
    const { container } = renderPage(
      <MapPage blueMapUrl="https://map.overworldatlas.example/" />,
      ['/map?x=-1129&y=119&z=1030'],
    )

    const expectedUrl =
      'https://map.overworldatlas.example/#updatedgs:-1129:119:1030:250:0:0:0:0:perspective'
    const iframe = container.querySelector('iframe')
    expect(iframe).toHaveAttribute('src', expectedUrl)
    expect(
      screen.getByText(/focused on overworld coordinates/i),
    ).toHaveTextContent('-1129, 119, 1030')
    expect(screen.getByRole('link', { name: 'Reset view' })).toHaveAttribute(
      'href',
      '/map',
    )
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
})
