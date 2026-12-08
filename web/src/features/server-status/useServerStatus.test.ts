import { describe, expect, it } from 'vitest'
import {
  getServerStatusRefetchInterval,
  serverStatusQueryKey,
  serverStatusQueryOptions,
  serverStatusRefetchInterval,
  serverStatusStaleTime,
  serverStatusUnavailableRefetchInterval,
} from './useServerStatus'

describe('server status query policy', () => {
  it('uses one stable key and bounded polling without outage retry storms', () => {
    const options = serverStatusQueryOptions()

    expect(options.queryKey).toBe(serverStatusQueryKey)
    expect(options.refetchInterval).toEqual(expect.any(Function))
    expect(options.refetchOnWindowFocus).toBe(true)
    expect(options.staleTime).toBe(serverStatusStaleTime)
    expect(options.retry).toBe(0)
  })

  it('rechecks unavailable status at server TTL and backs off to 30s on request failure', () => {
    expect(getServerStatusRefetchInterval({ state: 'online' })).toBe(
      serverStatusRefetchInterval,
    )
    expect(getServerStatusRefetchInterval({ state: 'offline' })).toBe(
      serverStatusRefetchInterval,
    )
    expect(getServerStatusRefetchInterval({ state: 'unavailable' })).toBe(
      serverStatusUnavailableRefetchInterval,
    )
    expect(getServerStatusRefetchInterval(undefined, true)).toBe(
      serverStatusRefetchInterval,
    )
  })
})
