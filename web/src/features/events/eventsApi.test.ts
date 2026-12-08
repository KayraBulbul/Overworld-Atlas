import { afterEach, describe, expect, it, vi } from 'vitest'
import { fetchEventBySlug, fetchEvents } from './eventsApi'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('eventsApi', () => {
  it('fetches status-filtered events and encoded detail slugs', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({}),
    })
    vi.stubGlobal('fetch', fetchMock)

    await fetchEvents({ status: 'past', page: 2, pageSize: 6 })
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/events?status=past&page=2&page_size=6',
      expect.objectContaining({ headers: { Accept: 'application/json' } }),
    )

    await fetchEventBySlug('end raid')
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/events/end%20raid',
      expect.objectContaining({ headers: { Accept: 'application/json' } }),
    )
  })
})
