import { screen } from '@testing-library/react'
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
        minecraft_id: '00000000-0000-0000-0000-000000000010',
        username: 'StoneLark',
      },
      published_at: '2026-07-24T02:00:00Z',
    },
    {
      slug: 'north-road-name',
      title: 'How the North Road Got Its Name',
      excerpt: 'An expedition log beyond the spruce line.',
      author: {
        minecraft_id: '00000000-0000-0000-0000-000000000011',
        username: 'MossByte',
      },
      published_at: '2026-07-12T02:00:00Z',
    },
  ],
  page: 1,
  page_size: 3,
  total_items: 2,
  total_pages: 1,
  has_previous: false,
  has_next: false,
}

const upcomingEventFixture = {
  status: 'upcoming',
  events: [
    {
      slug: 'end-city-expedition',
      title: 'End City Expedition',
      description: 'Restock rockets and bring spare gear.',
      organiser: {
        minecraft_id: '00000000-0000-0000-0000-000000000011',
        username: 'MossByte',
      },
      start_date: '2026-08-08T09:00:00Z',
      end_date: null,
      published_at: '2026-08-01T00:00:00Z',
      status: 'upcoming',
    },
  ],
  page: 1,
  page_size: 1,
  total_items: 1,
  total_pages: 1,
  has_previous: false,
  has_next: false,
}

function mockHomeApi({
  statusPayload = onlineStatusPayload,
  storiesPayload = storiesFixture,
  eventsPayload = upcomingEventFixture,
}: {
  statusPayload?: unknown
  storiesPayload?: unknown
  eventsPayload?: unknown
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
        name: 'A world shaped by the people who play it.',
      }),
    ).toBeInTheDocument()
    expect(
      screen
        .getByRole('heading', { name: 'Overworld Atlas Mountain' })
        .closest('.home-hero'),
    ).toBeInTheDocument()
    const heroImage = screen.getByRole('img', {
      name: /a path through overworld atlas mountain/i,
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
        page_size: 3,
        total_items: 0,
        total_pages: 0,
        has_previous: false,
        has_next: false,
      },
      eventsPayload: {
        status: 'upcoming',
        events: [],
        page: 1,
        page_size: 1,
        total_items: 0,
        total_pages: 0,
        has_previous: false,
        has_next: false,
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
  })

  it('preserves a known count when player names are unavailable', async () => {
    mockHomeApi({
      statusPayload: {
        ...onlineStatusPayload,
        player_sample_available: false,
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
})
