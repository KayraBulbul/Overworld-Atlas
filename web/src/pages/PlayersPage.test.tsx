import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { onlineStatusPayload } from '../test/serverStatusFixtures'
import { PlayersPage } from './PlayersPage'

afterEach(() => {
  vi.unstubAllGlobals()
})

const playersDirectoryFixture = {
  players: [
    {
      minecraftId: '00000000-0000-0000-0000-000000000001',
      username: 'MagicGN',
    },
    {
      minecraftId: '00000000-0000-0000-0000-000000000099',
      username: 'StoneLark',
    },
  ],
  page: 1,
  pageSize: 12,
  totalItems: 14,
  totalPages: 2,
  hasPrevious: false,
  hasNext: true,
}

function mockPlayersAndStatus({
  playersPayload = playersDirectoryFixture,
  playersOk = true,
  statusPayload = onlineStatusPayload,
}: {
  playersPayload?: unknown
  playersOk?: boolean
  statusPayload?: unknown
} = {}) {
  const fetchMock = vi.fn().mockImplementation((input: string) => {
    if (input.includes('/server/status')) {
      return Promise.resolve({
        ok: true,
        json: () => Promise.resolve(statusPayload),
      })
    }
    if (input.includes('/players')) {
      return Promise.resolve({
        ok: playersOk,
        status: playersOk ? 200 : 500,
        json: () => Promise.resolve(playersPayload),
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

describe('PlayersPage directory', () => {
  it('renders persistent players and only badges positively identified online players', async () => {
    mockPlayersAndStatus()
    renderWithQueryClient(
      <MemoryRouter>
        <PlayersPage />
      </MemoryRouter>,
    )

    expect(await screen.findAllByTestId('player-record')).toHaveLength(2)
    expect(screen.getByText('MagicGN')).toBeInTheDocument()
    expect(screen.getByText('StoneLark')).toBeInTheDocument()
    expect(screen.getByText('Online now')).toBeInTheDocument()
    expect(screen.queryByText('Directory member')).not.toBeInTheDocument()
    expect(screen.queryByText(/^Offline$/i)).not.toBeInTheDocument()
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled()
  })

  it('supports case-insensitive username search', async () => {
    const user = userEvent.setup()
    const fetchMock = mockPlayersAndStatus()

    renderWithQueryClient(
      <MemoryRouter>
        <PlayersPage />
      </MemoryRouter>,
    )

    await screen.findAllByTestId('player-record')
    await user.type(
      screen.getByLabelText('Search players by Minecraft username'),
      'magic',
    )
    await user.click(screen.getByRole('button', { name: 'Search' }))

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/players?page=1&page_size=12&search=magic'),
      expect.anything(),
    )
  })

  it('renders a successful empty state when no players are recorded', async () => {
    mockPlayersAndStatus({
      playersPayload: {
        players: [],
        page: 1,
        pageSize: 12,
        totalItems: 0,
        totalPages: 0,
        hasPrevious: false,
        hasNext: false,
      },
    })

    renderWithQueryClient(
      <MemoryRouter>
        <PlayersPage />
      </MemoryRouter>,
    )

    expect(
      await screen.findByText('No players recorded yet'),
    ).toBeInTheDocument()
  })

  it('renders an error state with retry when the directory request fails', async () => {
    mockPlayersAndStatus({ playersOk: false, playersPayload: {} })

    renderWithQueryClient(
      <MemoryRouter>
        <PlayersPage />
      </MemoryRouter>,
    )

    expect(
      await screen.findByText(
        'Unable to load player directory',
        {},
        { timeout: 3_000 },
      ),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Try again' }),
    ).toBeInTheDocument()
  })
})
