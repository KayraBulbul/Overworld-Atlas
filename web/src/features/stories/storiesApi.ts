import {
  fetchApi,
  mutateApi,
  type PaginationMeta,
  type PlayerProfile,
} from '../../api/client'

export type StoryCoverImage = {
  url: string
  thumbUrl: string
  width: number
  height: number
}

export type StorySummary = {
  slug: string
  title: string
  excerpt: string
  author: PlayerProfile
  publishedAt: string | null
  coverImage?: StoryCoverImage | null
}

export type StoryDetail = StorySummary & {
  body: string
  updatedAt: string | null
  isPublished?: boolean
  excerptIsAuto?: boolean
  canManage?: boolean
}

export type StoriesPage = PaginationMeta & {
  stories: StorySummary[]
}

export type FetchStoriesParams = {
  page?: number
  pageSize?: number
}

export type StoryWritePayload = {
  title: string
  excerpt?: string
  body: string
  isPublished: boolean
  coverUploadId?: string
  removeCover?: boolean
}

export function fetchStories(
  { page = 1, pageSize = 12 }: FetchStoriesParams = {},
  signal?: AbortSignal,
) {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })
  return fetchApi<StoriesPage>(`/stories?${params}`, signal)
}

export function fetchStoryBySlug(slug: string, signal?: AbortSignal) {
  return fetchApi<StoryDetail>(`/stories/${encodeURIComponent(slug)}`, signal)
}

export function createStory(payload: StoryWritePayload) {
  return mutateApi<StoryDetail>('/stories', 'POST', payload)
}

export function updateStory(slug: string, payload: StoryWritePayload) {
  return mutateApi<StoryDetail>(
    `/stories/${encodeURIComponent(slug)}`,
    'PATCH',
    payload,
  )
}

export function deleteStory(slug: string) {
  return mutateApi(`/stories/${encodeURIComponent(slug)}`, 'DELETE')
}
