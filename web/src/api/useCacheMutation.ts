import {
  useMutation,
  useQueryClient,
  type QueryClient,
  type QueryKey,
} from '@tanstack/react-query'

export function useCacheMutation<TData, TVariables = void>(
  mutationFn: (variables: TVariables) => Promise<TData>,
  invalidatedKeys: QueryKey[],
  updateCache?: (
    queryClient: QueryClient,
    data: TData,
    variables: TVariables,
  ) => void,
) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn,
    onSuccess: (data, variables) => {
      updateCache?.(queryClient, data, variables)
      for (const queryKey of invalidatedKeys) {
        void queryClient.invalidateQueries({ queryKey })
      }
    },
  })
}
