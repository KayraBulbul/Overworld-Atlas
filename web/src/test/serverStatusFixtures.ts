import { vi } from 'vitest'
import type { ServerStatus } from '../features/server-status/serverStatusApi'

export const onlineStatusPayload: ServerStatus = {
  state: 'online',
  onlinePlayers: 5,
  maxPlayers: 20,
  playerSampleAvailable: true,
  players: [
    {
      username: 'MagicGN',
      uuid: '00000000-0000-0000-0000-000000000001',
    },
    {
      username: 'Aurahimself',
      uuid: '00000000-0000-0000-0000-000000000002',
    },
    {
      username: 'Goose',
      uuid: '00000000-0000-0000-0000-000000000003',
    },
    {
      username: 'Pickle',
      uuid: '00000000-0000-0000-0000-000000000004',
    },
    {
      username: 'Moss',
      uuid: '00000000-0000-0000-0000-000000000005',
    },
  ],
  version: '26.2',
  protocolVersion: 776,
  checkedAt: '2026-08-01T04:07:17Z',
  stale: false,
  cached: false,
}

export function mockServerStatusFetch(
  payload: unknown = onlineStatusPayload,
  ok = true,
) {
  const fetchMock = vi.fn().mockResolvedValue({
    ok,
    status: ok ? 200 : 500,
    json: vi.fn().mockResolvedValue(payload),
  })

  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}
