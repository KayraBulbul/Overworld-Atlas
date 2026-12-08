import {
  keepPreviousData,
  useQuery,
  type QueryClient,
} from '@tanstack/react-query'
import {
  fetchStories,
  fetchStoryBySlug,
  type FetchStoriesParams,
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

export function useStories(params: FetchStoriesParams = {}) {
  return useQuery({
    queryKey: storiesQueryKey(params),
    queryFn: ({ signal }) => fetchStories(params, signal),
    placeholderData: keepPreviousData,
  })
}

export function useStory(slug: string) {
  return useQuery({
    queryKey: storyDetailQueryKey(slug),
    queryFn: ({ signal }) => fetchStoryBySlug(slug, signal),
    enabled: slug.length > 0,
  })
}
