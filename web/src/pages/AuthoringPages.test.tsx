import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AuthUser } from '../features/auth/authApi'
import { AuthContext } from '../features/auth/authContext'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { EventEditorPage } from './EventEditorPage'
import { StoryEditorPage } from './StoryEditorPage'

const memberUser: AuthUser = {
  userId: '00000000-0000-0000-0000-000000000002',
  discordId: '222222222222222222',
  discordUsername: 'moss_dc',
  discordGlobalName: 'MossByte',
  discordAvatarUrl: null,
  role: 'member',
  themePreference: null,
  player: {
    playerId: '00000000-0000-0000-0000-000000000102',
    minecraftId: '10000000-0000-0000-0000-000000000102',
    username: 'MossByte',
  },
  canAuthor: true,
}

describe('StoryEditorPage & EventEditorPage', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('creates a draft story and navigates to its detail route', async () => {
    const user = userEvent.setup()
    let sentBody: Record<string, unknown> | null = null

    vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
      const url = typeof input === 'string' ? input : input.toString()
      if (url.endsWith('/stories') && init?.method === 'POST') {
        sentBody = JSON.parse(String(init.body)) as Record<string, unknown>
        return Promise.resolve(
          new Response(
            JSON.stringify({
              slug: 'ice-road-log',
              title: 'Ice Road Log',
              excerpt: 'Building the nether ice highway.',
              body: 'Building the nether ice highway across the roof.',
              author: {
                minecraftId: memberUser.player!.minecraftId,
                username: 'MossByte',
              },
              publishedAt: null,
              updatedAt: '2026-12-08T10:00:00Z',
              isPublished: false,
              canManage: true,
            }),
            { status: 201, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      return Promise.reject(new Error(`Unexpected fetch: ${url}`))
    })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/new']}>
        <AuthContext
          value={{
            user: memberUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <Routes>
            <Route path="/stories/new" element={<StoryEditorPage />} />
            <Route path="/stories/:slug" element={<p>Story saved view</p>} />
          </Routes>
        </AuthContext>
      </MemoryRouter>,
    )

    await user.type(screen.getByLabelText('Title'), 'Ice Road Log')
    await user.type(
      screen.getByLabelText('Story body'),
      'Building the nether ice highway across the roof.',
    )
    await user.click(screen.getByRole('button', { name: 'Save as draft' }))

    await waitFor(() => {
      expect(screen.getByText('Story saved view')).toBeInTheDocument()
    })
    expect(sentBody).toEqual({
      title: 'Ice Road Log',
      body: 'Building the nether ice highway across the roof.',
      isPublished: false,
    })
  })

  it('keeps the excerpt input blank when editing a story whose excerpt was auto-generated', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = typeof input === 'string' ? input : input.toString()
      if (url.endsWith('/stories/auto-excerpt-story')) {
        return Promise.resolve(
          new Response(
            JSON.stringify({
              slug: 'auto-excerpt-story',
              title: 'Auto Excerpt Story',
              excerpt: 'Opening paragraph derived automatically.',
              excerptIsAuto: true,
              body: 'Opening paragraph derived automatically.',
              author: {
                minecraftId: memberUser.player!.minecraftId,
                username: 'MossByte',
              },
              publishedAt: null,
              updatedAt: '2026-12-08T10:00:00Z',
              isPublished: false,
              canManage: true,
            }),
            { status: 200, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      return Promise.reject(new Error(`Unexpected fetch: ${url}`))
    })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/stories/auto-excerpt-story/edit']}>
        <AuthContext
          value={{
            user: memberUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <Routes>
            <Route path="/stories/:slug/edit" element={<StoryEditorPage />} />
          </Routes>
        </AuthContext>
      </MemoryRouter>,
    )

    await waitFor(() => {
      expect(screen.getByLabelText('Title')).toHaveValue('Auto Excerpt Story')
    })
    expect(screen.getByLabelText('Excerpt (optional)')).toHaveValue('')
  })

  it('converts Melbourne event datetimes to UTC ISO when publishing an event', async () => {
    const user = userEvent.setup()
    let sentBody: Record<string, unknown> | null = null

    vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) => {
      const url = typeof input === 'string' ? input : input.toString()
      if (url.endsWith('/events') && init?.method === 'POST') {
        sentBody = JSON.parse(String(init.body)) as Record<string, unknown>
        return Promise.resolve(
          new Response(
            JSON.stringify({
              slug: 'beacon-night',
              title: 'Beacon Night',
              description: 'Gather at spawn for the beacon build.',
              organiser: {
                minecraftId: memberUser.player!.minecraftId,
                username: 'MossByte',
              },
              startDate: '2026-08-08T09:00:00.000Z',
              endDate: '2026-08-08T11:00:00.000Z',
              publishedAt: '2026-08-01T00:00:00Z',
              updatedAt: '2026-08-01T00:00:00Z',
              status: 'upcoming',
              isPublished: true,
              canManage: true,
            }),
            { status: 201, headers: { 'Content-Type': 'application/json' } },
          ),
        )
      }
      return Promise.reject(new Error(`Unexpected fetch: ${url}`))
    })

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/events/new']}>
        <AuthContext
          value={{
            user: memberUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <Routes>
            <Route path="/events/new" element={<EventEditorPage />} />
            <Route path="/events/:slug" element={<p>Event saved view</p>} />
          </Routes>
        </AuthContext>
      </MemoryRouter>,
    )

    await user.type(screen.getByLabelText('Title'), 'Beacon Night')
    await user.type(
      screen.getByLabelText('Start (Australia/Melbourne)'),
      '2026-08-08T19:00',
    )
    await user.type(
      screen.getByLabelText('End (Australia/Melbourne, optional)'),
      '2026-08-08T21:00',
    )
    await user.type(
      screen.getByLabelText('Event description'),
      'Gather at spawn for the beacon build.',
    )
    await user.click(screen.getByRole('button', { name: 'Publish event' }))

    await waitFor(() => {
      expect(screen.getByText('Event saved view')).toBeInTheDocument()
    })
    expect(sentBody).toEqual({
      title: 'Beacon Night',
      description: 'Gather at spawn for the beacon build.',
      startDate: '2026-08-08T09:00:00.000Z',
      endDate: '2026-08-08T11:00:00.000Z',
      isPublished: true,
    })
  })
})
