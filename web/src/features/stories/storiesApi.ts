import {
  fetchApiJson,
  isRecord,
  parsePaginationMeta,
  parsePlayerProfile,
  readNullableIsoString,
  readRequiredString,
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

function parseStorySummary(value: unknown, context: string): StorySummary {
  if (!isRecord(value)) {
    throw new Error(`Invalid story in ${context}.`)
  }

  return {
    slug: readRequiredString(value.slug, 'slug', context),
    title: readRequiredString(value.title, 'title', context),
    excerpt: readRequiredString(value.excerpt, 'excerpt', context),
    author: parsePlayerProfile(value.author, context),
    publishedAt: readNullableIsoString(
      value.published_at,
      'published_at',
      context,
    ),
  }
}

export function parseStoriesPage(value: unknown): StoriesPage {
  if (!isRecord(value)) {
    throw new Error('Invalid stories page response.')
  }

  if (!Array.isArray(value.stories)) {
    throw new Error('Invalid stories array in stories page response.')
  }

  const stories = value.stories.map((entry) =>
    parseStorySummary(entry, 'stories page response'),
  )
  const meta = parsePaginationMeta(value, 'stories page response')

  return {
    stories,
    ...meta,
  }
}

export function parseStoryDetail(value: unknown): StoryDetail {
  if (!isRecord(value)) {
    throw new Error('Invalid story detail response.')
  }

  const summary = parseStorySummary(value, 'story detail response')
  const body = readRequiredString(value.body, 'body', 'story detail response')
  const updatedAt = readNullableIsoString(
    value.updated_at,
    'updated_at',
    'story detail response',
  )

  return {
    ...summary,
    body,
    updatedAt,
  }
}

export async function fetchStories(
  { page = 1, pageSize = 12 }: FetchStoriesParams = {},
  signal?: AbortSignal,
): Promise<StoriesPage> {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })

  const payload = await fetchApiJson(`/stories?${params.toString()}`, signal)
  return parseStoriesPage(payload)
}

export async function fetchStoryBySlug(
  slug: string,
  signal?: AbortSignal,
): Promise<StoryDetail> {
  const payload = await fetchApiJson(
    `/stories/${encodeURIComponent(slug)}`,
    signal,
  )
  return parseStoryDetail(payload)
}
