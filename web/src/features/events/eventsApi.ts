import {
  fetchApi,
  type PaginationMeta,
  type PlayerProfile,
} from '../../api/client'

export type EventStatus = 'upcoming' | 'ongoing' | 'past'

export type EventSummary = {
  slug: string
  title: string
  description: string
  organiser: PlayerProfile
  startDate: string
  endDate: string | null
  publishedAt: string | null
  status: EventStatus
}

export type EventDetail = EventSummary & {
  updatedAt: string | null
}

export type EventsPage = PaginationMeta & {
  status: EventStatus
  events: EventSummary[]
}

export type FetchEventsParams = {
  status?: EventStatus
  page?: number
  pageSize?: number
}

export function fetchEvents(
  { status = 'upcoming', page = 1, pageSize = 12 }: FetchEventsParams = {},
  signal?: AbortSignal,
): Promise<EventsPage> {
  const params = new URLSearchParams({
    status,
    page: String(page),
    page_size: String(pageSize),
  })
  return fetchApi<EventsPage>(`/events?${params.toString()}`, signal)
}

export function fetchEventBySlug(
  slug: string,
  signal?: AbortSignal,
): Promise<EventDetail> {
  return fetchApi<EventDetail>(`/events/${encodeURIComponent(slug)}`, signal)
}
