import {
  fetchApiJson,
  isRecord,
  parsePaginationMeta,
  parsePlayerProfile,
  type PaginationMeta,
  type PlayerProfile,
} from '../../api/client'

export type PlayersPage = PaginationMeta & {
  players: PlayerProfile[]
}

export type FetchPlayersParams = {
  page?: number
  pageSize?: number
  search?: string
}

export function parsePlayersPage(value: unknown): PlayersPage {
  if (!isRecord(value)) {
    throw new Error('Invalid players page response.')
  }

  if (!Array.isArray(value.players)) {
    throw new Error('Invalid players array in players page response.')
  }

  const players = value.players.map((entry) =>
    parsePlayerProfile(entry, 'players page response'),
  )
  const meta = parsePaginationMeta(value, 'players page response')

  return {
    players,
    ...meta,
  }
}

export async function fetchPlayers(
  { page = 1, pageSize = 12, search = '' }: FetchPlayersParams = {},
  signal?: AbortSignal,
): Promise<PlayersPage> {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })

  const trimmedSearch = search.trim()
  if (trimmedSearch.length > 0) {
    params.set('search', trimmedSearch)
  }

  const payload = await fetchApiJson(`/players?${params.toString()}`, signal)
  return parsePlayersPage(payload)
}

export async function fetchPlayerByUsername(
  username: string,
  signal?: AbortSignal,
): Promise<PlayerProfile> {
  const payload = await fetchApiJson(
    `/players/${encodeURIComponent(username)}`,
    signal,
  )
  return parsePlayerProfile(payload, 'player detail response')
}
