import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'
import { resolveSecureBlueMapUrl } from '../api/blueMap'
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
    expect(resolveSecureBlueMapUrl('http://51.161.199.235:25674/')).toBeNull()
    expect(resolveSecureBlueMapUrl('javascript:alert(1)')).toBeNull()
  })

  it('embeds the live HTTPS BlueMap iframe and external link when configured', () => {
    const { container } = renderPage(
      <MapPage blueMapUrl="https://map.overworldatlas.example/" />,
    )

    const iframe = container.querySelector('iframe')
    expect(iframe).toBeInTheDocument()
    expect(iframe).toHaveAttribute('src', 'https://map.overworldatlas.example/')
    expect(
      screen.getByRole('link', { name: /open full map/i }),
    ).toHaveAttribute('href', 'https://map.overworldatlas.example/')
  })

  it('shows the complete screenshot fixture gallery', () => {
    renderPage(<ScreenshotsPage />)

    expect(screen.getAllByTestId('screenshot-entry')).toHaveLength(6)
  })
})
