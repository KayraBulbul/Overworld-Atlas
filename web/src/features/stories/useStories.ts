import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryClient,
} from '@tanstack/react-query'
import { accountStoriesQueryKey } from '../auth/useAuth'
import {
  createStory,
  deleteStory,
  fetchStories,
  fetchStoryBySlug,
  updateStory,
  type FetchStoriesParams,
  type StoryWritePayload,
} from './storiesApi'

export function storiesQueryKey(params: FetchStoriesParams) {
  return [
    'stories',
    'list',
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 12,
    },
  ] as const
}

export function storyDetailQueryKey(slug: string) {
  return ['stories', 'detail', slug] as const
}

export function prefetchStory(queryClient: QueryClient, slug: string) {
  if (!slug) {
    return
  }

  void queryClient.prefetchQuery({
    queryKey: storyDetailQueryKey(slug),
    queryFn: ({ signal }) => fetchStoryBySlug(slug, signal),
  })
}

export function useStories(
  params: FetchStoriesParams = {},
  options: { enabled?: boolean } = {},
) {
  return useQuery({
    queryKey: storiesQueryKey(params),
    queryFn: ({ signal }) => fetchStories(params, signal),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

export function useStory(slug: string) {
  return useQuery({
    queryKey: storyDetailQueryKey(slug),
    queryFn: ({ signal }) => fetchStoryBySlug(slug, signal),
    enabled: slug.length > 0,
  })
}

export function useCreateStory() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: StoryWritePayload) => createStory(payload),
    onSuccess: (created) => {
      queryClient.setQueryData(storyDetailQueryKey(created.slug), created)
      void queryClient.invalidateQueries({ queryKey: ['stories', 'list'] })
      void queryClient.invalidateQueries({ queryKey: accountStoriesQueryKey })
    },
  })
}

export function useUpdateStory(slug: string) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: StoryWritePayload) => updateStory(slug, payload),
    onSuccess: (updated) => {
      queryClient.setQueryData(storyDetailQueryKey(updated.slug), updated)
      void queryClient.invalidateQueries({ queryKey: ['stories', 'list'] })
      void queryClient.invalidateQueries({ queryKey: accountStoriesQueryKey })
    },
  })
}

export function useDeleteStory() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (slug: string) => deleteStory(slug),
    onSuccess: (_, slug) => {
      queryClient.removeQueries({ queryKey: storyDetailQueryKey(slug) })
      void queryClient.invalidateQueries({ queryKey: ['stories', 'list'] })
      void queryClient.invalidateQueries({ queryKey: accountStoriesQueryKey })
    },
  })
}
