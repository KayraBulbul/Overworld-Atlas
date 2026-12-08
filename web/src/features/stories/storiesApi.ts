import {
  fetchApi,
  type PaginationMeta,
  type PlayerProfile,
} from '../../api/client'

export type StorySummary = {
  slug: string
  title: string
  excerpt: string
  author: PlayerProfile
  publishedAt: string | null
}

export type StoryDetail = StorySummary & {
  body: string
  updatedAt: string | null
}

export type StoriesPage = PaginationMeta & {
  stories: StorySummary[]
}

export type FetchStoriesParams = {
  page?: number
  pageSize?: number
}

export function fetchStories(
  { page = 1, pageSize = 12 }: FetchStoriesParams = {},
  signal?: AbortSignal,
): Promise<StoriesPage> {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })
  return fetchApi<StoriesPage>(`/stories?${params.toString()}`, signal)
}

export function fetchStoryBySlug(
  slug: string,
  signal?: AbortSignal,
): Promise<StoryDetail> {
  return fetchApi<StoryDetail>(`/stories/${encodeURIComponent(slug)}`, signal)
}
