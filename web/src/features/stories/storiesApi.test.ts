import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import { fetchStories, fetchStoryBySlug } from './storiesApi'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('storiesApi', () => {
  it('fetches paginated stories and encoded story detail', async () => {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      json: () => Promise.resolve({}),
    })
    vi.stubGlobal('fetch', fetchMock)

    await fetchStories({ page: 2, pageSize: 3 })
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/stories?page=2&page_size=3',
      expect.objectContaining({ headers: { Accept: 'application/json' } }),
    )

    await fetchStoryBySlug('north road')
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/stories/north%20road',
      expect.objectContaining({ headers: { Accept: 'application/json' } }),
    )
  })

  it('extracts structured API errors on 404', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: false,
        status: 404,
        json: () =>
          Promise.resolve({
            error: { code: 'story_not_found', message: 'story not found' },
          }),
      }),
    )

    await expect(fetchStoryBySlug('missing')).rejects.toMatchObject({
      status: 404,
      code: 'story_not_found',
    } satisfies Partial<ApiError>)
  })
})
