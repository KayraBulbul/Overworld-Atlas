import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AuthUser } from '../features/auth/authApi'
import { AuthContext } from '../features/auth/authContext'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { StoriesPage } from './StoriesPage'
import { StoryDetailPage } from './StoryDetailPage'

const authorUser: AuthUser = {
  userId: '00000000-0000-0000-0000-000000000002',
  discordId: '222222222222222222',
  discordUsername: 'spizl_dc',
  discordGlobalName: 'Spizl',
  discordAvatarUrl: null,
  role: 'member',
  themePreference: null,
  player: {
    playerId: '00000000-0000-0000-0000-000000000102',
    minecraftId: '10000000-0000-0000-0000-000000000102',
    username: 'Spizl',
  },
  canAuthor: true,
}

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
                  minecraftId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                  username: 'StoneLark',
                },
                publishedAt: '2026-07-24T02:00:00Z',
              },
            ],
            page: 1,
            pageSize: 12,
            totalItems: 15,
            totalPages: 2,
            hasPrevious: false,
            hasNext: true,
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
    expect(document.querySelector('.story-artwork')).not.toBeInTheDocument()
    expect(
      document.querySelector('.story-archive-author .player-head-image'),
    ).toHaveAttribute(
      'src',
      expect.stringContaining('aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa'),
    )
    expect(screen.getByText('StoneLark')).toBeInTheDocument()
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
            pageSize: 12,
            totalItems: 0,
            totalPages: 0,
            hasPrevious: false,
            hasNext: false,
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
                  minecraftId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                  username: 'StoneLark',
                },
                publishedAt: '2026-07-24T02:00:00Z',
                updatedAt: '2026-07-24T02:00:00Z',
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

  it('publishes a draft story directly from the story detail page', async () => {
    const user = userEvent.setup()
    let patchBody: Record<string, unknown> | null = null

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string, init?: RequestInit) => {
        if (
          input.includes('/stories/testing-stories') &&
          init?.method === 'PATCH'
        ) {
          patchBody = JSON.parse(String(init.body)) as Record<string, unknown>
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'testing-stories',
                title: 'Testing stories',
                excerpt: 'nothing to see',
                excerptIsAuto: false,
                body: 'go away for at least 10 characters.',
                author: {
                  minecraftId: '10000000-0000-0000-0000-000000000102',
                  username: 'Spizl',
                },
                publishedAt: '2026-12-09T09:00:00Z',
                updatedAt: '2026-12-09T09:00:00Z',
                isPublished: true,
                canManage: true,
              }),
          })
        }
        if (input.includes('/stories/testing-stories')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'testing-stories',
                title: 'Testing stories',
                excerpt: 'nothing to see',
                excerptIsAuto: false,
                body: 'go away for at least 10 characters.',
                author: {
                  minecraftId: '10000000-0000-0000-0000-000000000102',
                  username: 'Spizl',
                },
                publishedAt: null,
                updatedAt: '2026-12-09T08:00:00Z',
                isPublished: false,
                canManage: true,
              }),
          })
        }
        return Promise.resolve({
          ok: false,
          status: 404,
          json: () => Promise.resolve({}),
        })
      }),
    )

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/testing-stories']}>
        <Routes>
          <Route path="/stories/:slug" element={<StoryDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    const publishButton = await screen.findByRole('button', {
      name: 'Publish story',
    })
    expect(screen.getByText('Draft')).toBeInTheDocument()

    await user.click(publishButton)

    await waitFor(() => {
      expect(
        screen.queryByRole('button', { name: 'Publish story' }),
      ).not.toBeInTheDocument()
    })
    expect(screen.queryByText('Draft')).not.toBeInTheDocument()
    expect(patchBody).toEqual({
      title: 'Testing stories',
      excerpt: 'nothing to see',
      body: 'go away for at least 10 characters.',
      isPublished: true,
    })
  })

  it('lets signed-in authors switch to their own drafts on the stories page', async () => {
    const user = userEvent.setup()

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string) => {
        if (input.includes('/account/stories')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                stories: [
                  {
                    slug: 'testing-stories',
                    title: 'Testing stories',
                    excerpt: 'nothing to see',
                    author: {
                      minecraftId: authorUser.player!.minecraftId,
                      username: 'Spizl',
                    },
                    publishedAt: null,
                    isPublished: false,
                    updatedAt: '2026-12-09T08:00:00Z',
                  },
                  {
                    slug: 'published-log',
                    title: 'Published Log',
                    excerpt: 'Already live.',
                    author: {
                      minecraftId: authorUser.player!.minecraftId,
                      username: 'Spizl',
                    },
                    publishedAt: '2026-12-08T08:00:00Z',
                    isPublished: true,
                    updatedAt: '2026-12-08T08:00:00Z',
                  },
                ],
              }),
          })
        }
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              stories: [],
              page: 1,
              pageSize: 12,
              totalItems: 0,
              totalPages: 0,
              hasPrevious: false,
              hasNext: false,
            }),
        })
      }),
    )

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories']}>
        <AuthContext
          value={{
            user: authorUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <StoriesPage />
        </AuthContext>
      </MemoryRouter>,
    )

    expect(
      await screen.findByText('No stories published yet'),
    ).toBeInTheDocument()

    const draftsButton = await screen.findByRole('button', {
      name: 'My drafts (1)',
    })
    await user.click(draftsButton)

    expect(
      await screen.findByRole('link', { name: 'Testing stories' }),
    ).toHaveAttribute('href', '/stories/testing-stories')
    expect(
      screen.getByRole('link', { name: 'Edit Testing stories' }),
    ).toHaveAttribute('href', '/stories/testing-stories/edit')
    expect(screen.queryByText('Published Log')).not.toBeInTheDocument()
  })

  it('omits excerpt when publishing a draft with excerptIsAuto and surfaces PATCH errors', async () => {
    const user = userEvent.setup()
    let patchBody: Record<string, unknown> | null = null
    let failPatch = true

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string, init?: RequestInit) => {
        if (input.includes('/stories/auto-draft') && init?.method === 'PATCH') {
          patchBody = JSON.parse(String(init.body)) as Record<string, unknown>
          if (failPatch) {
            return Promise.resolve({
              ok: false,
              status: 500,
              json: () =>
                Promise.resolve({
                  error: { code: 'internal_error', message: 'Publish failed' },
                }),
            })
          }
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'auto-draft',
                title: 'Auto Draft',
                excerpt: 'First sentence of the draft.',
                excerptIsAuto: true,
                body: 'First sentence of the draft.',
                author: {
                  minecraftId: '10000000-0000-0000-0000-000000000102',
                  username: 'Spizl',
                },
                publishedAt: '2026-12-09T09:00:00Z',
                updatedAt: '2026-12-09T09:00:00Z',
                isPublished: true,
                canManage: true,
              }),
          })
        }
        if (input.includes('/stories/auto-draft')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'auto-draft',
                title: 'Auto Draft',
                excerpt: 'First sentence of the draft.',
                excerptIsAuto: true,
                body: 'First sentence of the draft.',
                author: {
                  minecraftId: '10000000-0000-0000-0000-000000000102',
                  username: 'Spizl',
                },
                publishedAt: null,
                updatedAt: '2026-12-09T08:00:00Z',
                isPublished: false,
                canManage: true,
              }),
          })
        }
        return Promise.resolve({
          ok: false,
          status: 404,
          json: () => Promise.resolve({}),
        })
      }),
    )

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/auto-draft']}>
        <Routes>
          <Route path="/stories/:slug" element={<StoryDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    const publishButton = await screen.findByRole('button', {
      name: 'Publish story',
    })
    await user.click(publishButton)

    expect(await screen.findByRole('alert')).toHaveTextContent('Publish failed')
    expect(publishButton).toBeEnabled()
    expect(patchBody).toEqual({
      title: 'Auto Draft',
      body: 'First sentence of the draft.',
      isPublished: true,
    })
    expect(patchBody).not.toHaveProperty('excerpt')

    failPatch = false
    await user.click(publishButton)

    await waitFor(() => {
      expect(
        screen.queryByRole('button', { name: 'Publish story' }),
      ).not.toBeInTheDocument()
    })
  })

  it('aborts publishing without sending PATCH when the pre-publish refresh fails', async () => {
    const user = userEvent.setup()
    let getCount = 0
    let patchCalled = false

    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string, init?: RequestInit) => {
        if (
          input.includes('/stories/stale-draft') &&
          init?.method === 'PATCH'
        ) {
          patchCalled = true
          return Promise.resolve({ ok: true, json: () => Promise.resolve({}) })
        }
        if (input.includes('/stories/stale-draft')) {
          getCount += 1
          if (getCount === 1) {
            return Promise.resolve({
              ok: true,
              json: () =>
                Promise.resolve({
                  slug: 'stale-draft',
                  title: 'Stale Draft',
                  excerpt: 'Initial cached version.',
                  excerptIsAuto: false,
                  body: 'Initial cached body text.',
                  author: {
                    minecraftId: '10000000-0000-0000-0000-000000000102',
                    username: 'Spizl',
                  },
                  publishedAt: null,
                  updatedAt: '2026-12-09T08:00:00Z',
                  isPublished: false,
                  canManage: true,
                }),
            })
          }
          return Promise.resolve({
            ok: false,
            status: 503,
            json: () =>
              Promise.resolve({
                error: {
                  code: 'service_unavailable',
                  message: 'Temporary refresh outage',
                },
              }),
          })
        }
        return Promise.resolve({
          ok: false,
          status: 404,
          json: () => Promise.resolve({}),
        })
      }),
    )

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/stale-draft']}>
        <Routes>
          <Route path="/stories/:slug" element={<StoryDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    const publishButton = await screen.findByRole('button', {
      name: 'Publish story',
    })
    await user.click(publishButton)

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Temporary refresh outage',
    )
    expect(patchCalled).toBe(false)
    expect(publishButton).toBeEnabled()
  })

  it('renders optional story cover thumbnail on list and hero banner on detail', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation((input: string) => {
        if (input.includes('/stories/covered-tale')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                slug: 'covered-tale',
                title: 'Covered Tale',
                excerpt: 'A story with a cover.',
                body: 'Full body text of the covered tale.',
                author: {
                  minecraftId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                  username: 'StoneLark',
                },
                publishedAt: '2026-12-09T08:00:00Z',
                updatedAt: '2026-12-09T08:00:00Z',
                isPublished: true,
                canManage: false,
                coverImage: {
                  url: 'https://media.example.com/story-covers/orig/c1.png',
                  thumbUrl:
                    'https://media.example.com/story-covers/thumb/c1.webp',
                  width: 1920,
                  height: 1080,
                },
              }),
          })
        }
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              stories: [
                {
                  slug: 'covered-tale',
                  title: 'Covered Tale',
                  excerpt: 'A story with a cover.',
                  author: {
                    minecraftId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
                    username: 'StoneLark',
                  },
                  publishedAt: '2026-12-09T08:00:00Z',
                  coverImage: {
                    url: 'https://media.example.com/story-covers/orig/c1.png',
                    thumbUrl:
                      'https://media.example.com/story-covers/thumb/c1.webp',
                    width: 1920,
                    height: 1080,
                  },
                },
              ],
              page: 1,
              pageSize: 12,
              totalItems: 1,
              totalPages: 1,
              hasPrevious: false,
              hasNext: false,
            }),
        })
      }),
    )

    const { unmount } = renderWithQueryClient(
      <MemoryRouter>
        <StoriesPage />
      </MemoryRouter>,
    )

    expect(
      await screen.findByRole('link', { name: 'Covered Tale' }),
    ).toHaveAttribute('href', '/stories/covered-tale')
    const listCoverLink = document.querySelector('.story-archive-cover')
    expect(listCoverLink).toHaveAttribute('href', '/stories/covered-tale')
    expect(listCoverLink).toHaveAttribute('aria-hidden', 'true')
    expect(listCoverLink).toHaveAttribute('tabindex', '-1')
    unmount()

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/covered-tale']}>
        <Routes>
          <Route path="/stories/:slug" element={<StoryDetailPage />} />
        </Routes>
      </MemoryRouter>,
    )

    expect(
      await screen.findByRole('heading', { name: 'Covered Tale' }),
    ).toBeInTheDocument()
    const heroCover = document.querySelector('.story-detail-cover-img')
    expect(heroCover).toHaveAttribute(
      'src',
      'https://media.example.com/story-covers/orig/c1.png',
    )
    expect(heroCover).toHaveAttribute('alt', '')
  })
})
