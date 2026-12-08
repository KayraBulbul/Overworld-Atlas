import {
  fetchApi,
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

export function fetchPlayers(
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

  return fetchApi<PlayersPage>(`/players?${params.toString()}`, signal)
}
