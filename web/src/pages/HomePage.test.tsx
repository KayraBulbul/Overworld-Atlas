import { fireEvent, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { siteContent } from '../content/siteContent'
import { AccessPreviewProvider } from '../features/access/AccessPreviewProvider'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { onlineStatusPayload } from '../test/serverStatusFixtures'
import { HomePage } from './HomePage'

afterEach(() => {
  vi.unstubAllGlobals()
})

const storiesFixture = {
  stories: [
    {
      slug: 'bridge-beneath-the-fog',
      title: 'The Bridge Beneath the Fog',
      excerpt: 'Three rebuilds and two missing shulker boxes.',
      author: {
        minecraftId: '00000000-0000-0000-0000-000000000010',
        username: 'StoneLark',
      },
      publishedAt: '2026-07-24T02:00:00Z',
    },
    {
      slug: 'north-road-name',
      title: 'How the North Road Got Its Name',
      excerpt: 'An expedition log beyond the spruce line.',
      author: {
        minecraftId: '00000000-0000-0000-0000-000000000011',
        username: 'MossByte',
      },
      publishedAt: '2026-07-12T02:00:00Z',
    },
  ],
  page: 1,
  pageSize: 3,
  totalItems: 2,
  totalPages: 1,
  hasPrevious: false,
  hasNext: false,
}

const upcomingEventFixture = {
  status: 'upcoming',
  events: [
    {
      slug: 'end-city-expedition',
      title: 'End City Expedition',
      description: 'Restock rockets and bring spare gear.',
      organiser: {
        minecraftId: '00000000-0000-0000-0000-000000000011',
        username: 'MossByte',
      },
      startDate: '2026-08-08T09:00:00Z',
      endDate: null,
      publishedAt: '2026-08-01T00:00:00Z',
      status: 'upcoming',
    },
  ],
  page: 1,
  pageSize: 1,
  totalItems: 1,
  totalPages: 1,
  hasPrevious: false,
  hasNext: false,
}

const screenshotsFixture = {
  screenshots: [
    {
      id: '90000000-0000-0000-0000-000000000001',
      title: 'First light over Goon Mountain',
      caption: 'Morning mist over the valley',
      imageUrl: 'https://media.example.com/screenshots/orig/1.png',
      thumbUrl: 'https://media.example.com/screenshots/thumb/1.webp',
      width: 1920,
      height: 1080,
      takenAt: '2026-07-26T00:00:00Z',
      createdAt: '2026-07-26T00:00:00Z',
      dimension: 'overworld',
      coordinates: { x: -1129, y: 119, z: 1030 },
      uploader: {
        minecraftId: '00000000-0000-0000-0000-000000000010',
        username: 'StoneLark',
      },
      canManage: false,
    },
  ],
  page: 1,
  pageSize: 4,
  totalItems: 1,
  totalPages: 1,
  hasPrevious: false,
  hasNext: false,
}

function mockHomeApi({
  statusPayload = onlineStatusPayload,
  storiesPayload = storiesFixture,
  eventsPayload = upcomingEventFixture,
  screenshotsPayload = screenshotsFixture,
}: {
  statusPayload?: unknown
  storiesPayload?: unknown
  eventsPayload?: unknown
  screenshotsPayload?: unknown
} = {}) {
  const fetchMock = vi.fn().mockImplementation((input: string) => {
    if (input.includes('/server/status')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(statusPayload),
      })
    }
    if (input.includes('/stories')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(storiesPayload),
      })
    }
    if (input.includes('/events')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(eventsPayload),
      })
    }
    if (input.includes('/screenshots')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(screenshotsPayload),
      })
    }
    return Promise.resolve({
      ok: false,
      status: 404,
      json: () => Promise.resolve({}),
    })
  })

  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

describe('HomePage', () => {
  it('renders live status, stories, and next event while preserving the approved composition', async () => {
    mockHomeApi()
    renderWithQueryClient(
      <MemoryRouter>
        <AccessPreviewProvider>
          <HomePage />
        </AccessPreviewProvider>
      </MemoryRouter>,
    )

    expect(
      screen.getByRole('heading', {
        name: 'A world shaped by gooners.',
      }),
    ).toBeInTheDocument()
    expect(
      screen
        .getByRole('heading', { name: 'Goon Mountain' })
        .closest('.home-hero'),
    ).toBeInTheDocument()
    const heroImage = screen.getByRole('img', {
      name: /a path through goon mountain/i,
    })
    expect(heroImage).toHaveAttribute('src', siteContent.settlement.imageSrc)
    expect(heroImage).toHaveAttribute(
      'srcset',
      siteContent.settlement.imageSrcSet,
    )
    expect(screen.getByText('-1129, 119, 1030')).toBeInTheDocument()
    expect(screen.getByText('The promised land')).toBeInTheDocument()
    expect(await screen.findAllByTestId('player-preview')).toHaveLength(4)
    expect(screen.getByText('Online · 5/20 players')).toBeInTheDocument()

    expect(
      await screen.findByRole('link', { name: 'The Bridge Beneath the Fog' }),
    ).toHaveAttribute('href', '/stories/bridge-beneath-the-fog')
    expect(await screen.findAllByTestId('home-story-entry')).toHaveLength(2)
    expect(
      document.querySelector('.story-author .player-head-image'),
    ).toHaveAttribute(
      'src',
      expect.stringContaining('00000000-0000-0000-0000-000000000010'),
    )
    expect(
      document.querySelector('.featured-event-organiser .player-head-image'),
    ).toHaveAttribute(
      'src',
      expect.stringContaining('00000000-0000-0000-0000-000000000011'),
    )
    expect(document.querySelector('.map-window-title')).toHaveTextContent(
      'World map',
    )
    expect(document.querySelector('.map-window-controls')).toBeNull()

    expect(
      await screen.findByRole('heading', { name: 'End City Expedition' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('link', { name: 'View event details' }),
    ).toHaveAttribute('href', '/events/end-city-expedition')

    expect(
      screen.getByRole('link', { name: /explore the full world/i }),
    ).toHaveAttribute('href', '/map')
    expect(
      screen.getByRole('link', { name: /open the gallery/i }),
    ).toHaveAttribute('href', '/screenshots')
    expect(
      await screen.findByRole('heading', {
        name: 'First light over Goon Mountain',
      }),
    ).toBeInTheDocument()
    expect(
      screen
        .getByRole('heading', { name: 'First light over Goon Mountain' })
        .closest('a'),
    ).toHaveAttribute(
      'href',
      '/screenshots?view=90000000-0000-0000-0000-000000000001',
    )
    expect(screen.getByRole('button', { name: 'Request Access' })).toBeEnabled()

    const storiesSection = screen
      .getByRole('heading', { name: 'Recent stories' })
      .closest('section')
    const eventsSection = screen
      .getByRole('heading', { name: 'End City Expedition' })
      .closest('section')

    expect(storiesSection?.parentElement).toBe(eventsSection?.parentElement)
    expect(document.querySelector('#map')).toHaveClass('section-heading')
    expect(document.querySelector('#stories')).toHaveClass(
      'story-ledger-heading',
    )
  })

  it('handles empty production story and event tables gracefully', async () => {
    mockHomeApi({
      storiesPayload: {
        stories: [],
        page: 1,
        pageSize: 3,
        totalItems: 0,
        totalPages: 0,
        hasPrevious: false,
        hasNext: false,
      },
      eventsPayload: {
        status: 'upcoming',
        events: [],
        page: 1,
        pageSize: 1,
        totalItems: 0,
        totalPages: 0,
        hasPrevious: false,
        hasNext: false,
      },
      screenshotsPayload: {
        screenshots: [],
        page: 1,
        pageSize: 4,
        totalItems: 0,
        totalPages: 0,
        hasPrevious: false,
        hasNext: false,
      },
    })

    renderWithQueryClient(
      <MemoryRouter>
        <AccessPreviewProvider>
          <HomePage />
        </AccessPreviewProvider>
      </MemoryRouter>,
    )

    expect(
      await screen.findByText('No stories have been published yet.'),
    ).toBeInTheDocument()
    expect(
      await screen.findByRole('heading', { name: 'No upcoming events' }),
    ).toBeInTheDocument()
    expect(
      await screen.findByText('No screenshots have been shared yet.'),
    ).toBeInTheDocument()
  })

  it('preserves a known count when player names are unavailable', async () => {
    mockHomeApi({
      statusPayload: {
        ...onlineStatusPayload,
        playerSampleAvailable: false,
        players: [],
      },
    })
    renderWithQueryClient(
      <MemoryRouter>
        <AccessPreviewProvider>
          <HomePage />
        </AccessPreviewProvider>
      </MemoryRouter>,
    )

    expect(await screen.findByText('Online · 5/20 players')).toBeInTheDocument()
    expect(screen.getByText('5 players online')).toBeInTheDocument()
    expect(screen.getByText(/names are not available/)).toBeInTheDocument()
    expect(screen.queryByTestId('player-preview')).not.toBeInTheDocument()
  })

  it('defers loading the BlueMap vantage until clicked and supports closing it', () => {
    mockHomeApi()
    const { container } = renderWithQueryClient(
      <MemoryRouter>
        <AccessPreviewProvider>
          <HomePage blueMapUrl="https://map.overworldatlas.example/" />
        </AccessPreviewProvider>
      </MemoryRouter>,
    )

    expect(screen.queryByText(/not live/i)).not.toBeInTheDocument()
    expect(container.querySelector('.map-window-controls')).toBeNull()
    expect(container.querySelector('iframe')).not.toBeInTheDocument()
    expect(
      screen.getByRole('img', { name: /stylised atlas preview/i }),
    ).toBeInTheDocument()
    expect(
      screen.getByText('Live 3D BlueMap · Click to load inline'),
    ).toBeInTheDocument()

    fireEvent.click(
      screen.getByRole('button', { name: 'Load interactive map' }),
    )

    const iframe = container.querySelector('iframe')
    expect(iframe).toBeInTheDocument()
    expect(iframe).toHaveAttribute(
      'src',
      `https://map.overworldatlas.example/${siteContent.server.blueMapHomeHash}`,
    )
    expect(iframe).toHaveClass('bluemap-frame-vantage')
    expect(iframe).not.toHaveAttribute('inert')
    expect(iframe).not.toHaveAttribute('aria-hidden')
    expect(iframe).toHaveAttribute('sandbox', 'allow-scripts allow-same-origin')
    expect(iframe).not.toHaveAttribute('allow')
    expect(screen.getByText('Loading live world map...')).toBeInTheDocument()
    expect(
      screen.getByText('Live 3D BlueMap · Drag to look around'),
    ).toBeInTheDocument()

    fireEvent.load(iframe!)
    expect(
      screen.queryByText('Loading live world map...'),
    ).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: 'Close preview' }))
    expect(container.querySelector('iframe')).not.toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Load interactive map' }),
    ).toBeInTheDocument()
  })

  it('keeps the static preview when no HTTPS BlueMap URL is configured', () => {
    mockHomeApi()
    const { container } = renderWithQueryClient(
      <MemoryRouter>
        <AccessPreviewProvider>
          <HomePage blueMapUrl="" />
        </AccessPreviewProvider>
      </MemoryRouter>,
    )

    expect(container.querySelector('iframe')).not.toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Load interactive map' }),
    ).not.toBeInTheDocument()
    expect(
      screen.getByText('Static atlas preview / Not live'),
    ).toBeInTheDocument()
  })
})
