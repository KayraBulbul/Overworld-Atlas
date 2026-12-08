import { screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { EventDetailPage } from './EventDetailPage'
import { EventsPage } from './EventsPage'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('Events pages', () => {
  it('separates ongoing, upcoming, and past events with Melbourne times', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string) => {
        if (input.includes('status=ongoing')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                status: 'ongoing',
                events: [
                  {
                    slug: 'live-build',
                    title: 'Live Dock Build',
                    description: 'Building right now.',
                    organiser: {
                      minecraft_id: 'cccccccc-cccc-cccc-cccc-cccccccccccc',
                      username: 'StoneLark',
                    },
                    start_date: '2026-08-08T08:00:00Z',
                    end_date: '2026-08-08T11:00:00Z',
                    published_at: '2026-08-01T00:00:00Z',
                    status: 'ongoing',
                  },
                ],
                page: 1,
                page_size: 12,
                total_items: 1,
                total_pages: 1,
                has_previous: false,
                has_next: false,
              }),
          })
        }
        if (input.includes('status=upcoming')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                status: 'upcoming',
                events: [
                  {
                    slug: 'end-city-expedition',
                    title: 'End City Expedition',
                    description: 'Bring spare gear.',
                    organiser: {
                      minecraft_id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
                      username: 'MossByte',
                    },
                    start_date: '2026-08-08T09:00:00Z',
                    end_date: null,
                    published_at: '2026-08-01T00:00:00Z',
                    status: 'upcoming',
                  },
                ],
                page: 1,
                page_size: 12,
                total_items: 1,
                total_pages: 1,
                has_previous: false,
                has_next: false,
              }),
          })
        }
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              status: 'past',
              events: [],
              page: 1,
              page_size: 12,
              total_items: 0,
              total_pages: 0,
              has_previous: false,
              has_next: false,
            }),
        })
      }),
    )

    renderWithQueryClient(
      <MemoryRouter>
        <EventsPage />
      </MemoryRouter>,
    )

    expect(
      await screen.findByRole('heading', { name: 'Happening now' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'Upcoming events' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('heading', { name: 'Past events' }),
    ).toBeInTheDocument()
    expect(
      await screen.findByRole('link', { name: 'End City Expedition' }),
    ).toHaveAttribute('href', '/events/end-city-expedition')
    expect(
      screen.getByText('No past events have been recorded in the archive yet.'),
    ).toBeInTheDocument()
  })

  it('renders event detail and handles 404 not found', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string) => {
        if (input.includes('/events/end-city-expedition')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'end-city-expedition',
                title: 'End City Expedition',
                description: 'Meet at the stronghold portal.',
                organiser: {
                  minecraft_id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
                  username: 'MossByte',
                },
                start_date: '2026-08-08T09:00:00Z',
                end_date: '2026-08-08T11:00:00Z',
                published_at: '2026-08-01T00:00:00Z',
                updated_at: '2026-08-01T00:00:00Z',
                status: 'upcoming',
              }),
          })
        }
        return Promise.resolve({
          ok: false,
          status: 404,
          json: () =>
            Promise.resolve({
              error: { code: 'event_not_found', message: 'event not found' },
            }),
        })
      }),
    )

    const { unmount } = renderWithQueryClient(
      <MemoryRouter initialEntries={['/events/end-city-expedition']}>
        <Routes>
          <Route path="/events/:slug" element={<EventDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    expect(
      await screen.findByRole('heading', { name: 'End City Expedition' }),
    ).toBeInTheDocument()
    expect(screen.getByText('Upcoming')).toBeInTheDocument()
    expect(screen.getByText('MossByte')).toBeInTheDocument()
    expect(screen.getByText(/Australia\/Melbourne/)).toBeInTheDocument()

    unmount()

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/events/missing-event']}>
        <Routes>
          <Route path="/events/:slug" element={<EventDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    expect(await screen.findByText('Event not found')).toBeInTheDocument()
  })
})
