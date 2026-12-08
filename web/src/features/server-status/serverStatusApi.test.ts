import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../../api/client'
import {
  mockServerStatusFetch,
  onlineStatusPayload,
} from '../../test/serverStatusFixtures'
import { buildPlayerHeadUrl, fetchServerStatus } from './serverStatusApi'

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('server status API', () => {
  it('requests the versioned endpoint and forwards the abort signal', async () => {
    const fetchMock = mockServerStatusFetch()
    const controller = new AbortController()

    await expect(fetchServerStatus(controller.signal)).resolves.toEqual(
      onlineStatusPayload,
    )
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/server/status',
      expect.objectContaining({
        headers: { Accept: 'application/json' },
        signal: controller.signal,
      }),
    )
  })

  it('throws ApiError for non-successful HTTP responses', async () => {
    mockServerStatusFetch(
      { error: { code: 'unavailable', message: 'Status unavailable' } },
      false,
    )

    await expect(fetchServerStatus()).rejects.toBeInstanceOf(ApiError)
  })

  it('builds an encoded overlay-aware Mineatar face URL', () => {
    expect(buildPlayerHeadUrl('player id')).toBe(
      'https://api.mineatar.io/face/player%20id?scale=8&overlay=true',
    )
  })
})
