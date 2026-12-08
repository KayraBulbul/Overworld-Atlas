import { useQuery } from '@tanstack/react-query'
import { ApiError } from '../../api/client'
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

export function useStories(params: FetchStoriesParams = {}) {
  return useQuery({
    queryKey: storiesQueryKey(params),
    queryFn: ({ signal }) => fetchStories(params, signal),
    staleTime: 30_000,
    retry: 1,
  })
}

export function useStory(slug: string) {
  return useQuery({
    queryKey: storyDetailQueryKey(slug),
    queryFn: ({ signal }) => fetchStoryBySlug(slug, signal),
    enabled: slug.length > 0,
    staleTime: 30_000,
    retry: (failureCount, error) => {
      if (error instanceof ApiError && error.status === 404) {
        return false
      }
      return failureCount < 1
    },
  })
}
