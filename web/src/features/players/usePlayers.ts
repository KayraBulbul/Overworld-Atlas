import { useQuery } from '@tanstack/react-query'
import { fetchPlayers, type FetchPlayersParams } from './playersApi'

export function playersQueryKey(params: FetchPlayersParams) {
  return [
    'players',
    'list',
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 12,
      search: (params.search ?? '').trim(),
    },
  ] as const
}

export function usePlayers(params: FetchPlayersParams = {}) {
  return useQuery({
    queryKey: playersQueryKey(params),
    queryFn: ({ signal }) => fetchPlayers(params, signal),
    staleTime: 30_000,
    retry: 1,
  })
}
