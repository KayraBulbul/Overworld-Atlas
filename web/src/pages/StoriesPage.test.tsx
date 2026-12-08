import { screen } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { StoriesPage } from './StoriesPage'
import { StoryDetailPage } from './StoryDetailPage'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('Stories pages', () => {
  it('renders paginated published stories linking to their detail routes', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: () =>
          Promise.resolve({
            stories: [
              {
                slug: 'bridge-beneath-the-fog',
                title: 'The Bridge Beneath the Fog',
                excerpt: 'Three rebuilds and two missing shulker boxes.',
                author: {
                  minecraft_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                  username: 'StoneLark',
                },
                published_at: '2026-07-24T02:00:00Z',
              },
            ],
            page: 1,
            page_size: 12,
            total_items: 15,
            total_pages: 2,
            has_previous: false,
            has_next: true,
          }),
      }),
    )

    renderWithQueryClient(
      <MemoryRouter>
        <StoriesPage />
      </MemoryRouter>,
    )

    expect(
      await screen.findByRole('link', { name: 'The Bridge Beneath the Fog' }),
    ).toHaveAttribute('href', '/stories/bridge-beneath-the-fog')
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled()
  })

  it('renders a successful empty archive state', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        json: () =>
          Promise.resolve({
            stories: [],
            page: 1,
            page_size: 12,
            total_items: 0,
            total_pages: 0,
            has_previous: false,
            has_next: false,
          }),
      }),
    )

    renderWithQueryClient(
      <MemoryRouter>
        <StoriesPage />
      </MemoryRouter>,
    )

    expect(
      await screen.findByText('No stories published yet'),
    ).toBeInTheDocument()
  })

  it('renders story detail content and handles 404 not found', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string) => {
        if (input.includes('/stories/bridge-beneath-the-fog')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'bridge-beneath-the-fog',
                title: 'The Bridge Beneath the Fog',
                excerpt: 'Short summary.',
                body: 'First paragraph.\n\nSecond paragraph.',
                author: {
                  minecraft_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                  username: 'StoneLark',
                },
                published_at: '2026-07-24T02:00:00Z',
                updated_at: '2026-07-24T02:00:00Z',
              }),
          })
        }
        return Promise.resolve({
          ok: false,
          status: 404,
          json: () =>
            Promise.resolve({
              error: { code: 'story_not_found', message: 'story not found' },
            }),
        })
      }),
    )

    const { unmount } = renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/bridge-beneath-the-fog']}>
        <Routes>
          <Route path="/stories/:slug" element={<StoryDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    expect(
      await screen.findByRole('heading', {
        name: 'The Bridge Beneath the Fog',
      }),
    ).toBeInTheDocument()
    expect(screen.getByText('First paragraph.')).toBeInTheDocument()
    expect(screen.getByText('Second paragraph.')).toBeInTheDocument()
    expect(screen.getByText('StoneLark')).toBeInTheDocument()

    unmount()

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/missing-story']}>
        <Routes>
          <Route path="/stories/:slug" element={<StoryDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    expect(await screen.findByText('Story not found')).toBeInTheDocument()
  })
})
