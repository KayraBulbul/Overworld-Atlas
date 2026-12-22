import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { fetchPlayers, type FetchPlayersParams } from './playersApi'

export function usePlayers({
  page = 1,
  pageSize = 12,
  search = '',
}: FetchPlayersParams = {}) {
  const params = { page, pageSize, search: search.trim() }

  return useQuery({
    queryKey: ['players', 'list', params],
    queryFn: ({ signal }) => fetchPlayers(params, signal),
    placeholderData: keepPreviousData,
  })
}
