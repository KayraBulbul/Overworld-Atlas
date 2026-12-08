import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchPlayers } from './playersApi'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('playersApi', () => {
  it('builds pagination and trimmed search query params', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: () =>
        Promise.resolve({
          players: [],
          page: 2,
          pageSize: 6,
          totalItems: 0,
          totalPages: 0,
          hasPrevious: true,
          hasNext: false,
        }),
    })
    vi.stubGlobal('fetch', fetchMock)

    await fetchPlayers({ page: 2, pageSize: 6, search: '  magic  ' })

    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/players?page=2&page_size=6&search=magic',
      expect.objectContaining({ headers: { Accept: 'application/json' } }),
    )
  })
})
