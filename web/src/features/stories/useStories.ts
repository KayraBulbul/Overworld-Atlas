import { keepPreviousData, queryOptions, useQuery } from '@tanstack/react-query'
import { useCacheMutation } from '../../api/useCacheMutation'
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

const storyListKeys = [['stories', 'list'], accountStoriesQueryKey]

export function storyQueryOptions(slug: string) {
  return queryOptions({
    queryKey: ['stories', 'detail', slug],
    queryFn: ({ signal }) => fetchStoryBySlug(slug, signal),
  })
}

export function useStories(
  { page = 1, pageSize = 12 }: FetchStoriesParams = {},
  { enabled = true }: { enabled?: boolean } = {},
) {
  const params = { page, pageSize }

  return useQuery({
    queryKey: ['stories', 'list', params],
    queryFn: ({ signal }) => fetchStories(params, signal),
    placeholderData: keepPreviousData,
    enabled,
  })
}

export function useStory(slug: string) {
  return useQuery({ ...storyQueryOptions(slug), enabled: slug.length > 0 })
}

function useSaveStory(
  save: (payload: StoryWritePayload) => ReturnType<typeof createStory>,
) {
  return useCacheMutation(save, storyListKeys, (queryClient, saved) =>
    queryClient.setQueryData(storyQueryOptions(saved.slug).queryKey, saved),
  )
}

export function useCreateStory() {
  return useSaveStory(createStory)
}

export function useUpdateStory(slug: string) {
  return useSaveStory((payload) => updateStory(slug, payload))
}

export function useDeleteStory() {
  return useCacheMutation(deleteStory, storyListKeys, (queryClient, _, slug) =>
    queryClient.removeQueries(storyQueryOptions(slug)),
  )
}
