import { fetchApi } from '../../api/client'

export type ServerStatusState = 'online' | 'offline' | 'unavailable'

export type ServerStatusPlayer = {
  username: string
  uuid: string
}

export type ServerStatus = {
  state: ServerStatusState
  onlinePlayers: number | null
  maxPlayers: number | null
  playerSampleAvailable: boolean | null
  players: ServerStatusPlayer[] | null
  version: string | null
  protocolVersion: number | null
  checkedAt: string
  stale: boolean
  cached: boolean
}

export function fetchServerStatus(signal?: AbortSignal): Promise<ServerStatus> {
  return fetchApi<ServerStatus>('/server/status', signal)
}

export function buildPlayerHeadUrl(uuid: string) {
  return `https://api.mineatar.io/face/${encodeURIComponent(uuid)}?scale=8&overlay=true`
}

export const playerHeadFallbackUrl = '/images/players/steve-head.png'
