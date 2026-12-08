import {
  fetchApi,
  mutateApi,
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
  isPublished?: boolean
  canManage?: boolean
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

export type EventWritePayload = {
  title: string
  description: string
  startDate: string
  endDate: string | null
  isPublished: boolean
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

export function createEvent(payload: EventWritePayload): Promise<EventDetail> {
  return mutateApi<EventDetail>('/events', 'POST', payload)
}

export function updateEvent(
  slug: string,
  payload: EventWritePayload,
): Promise<EventDetail> {
  return mutateApi<EventDetail>(
    `/events/${encodeURIComponent(slug)}`,
    'PATCH',
    payload,
  )
}

export function deleteEvent(slug: string): Promise<void> {
  return mutateApi<void>(`/events/${encodeURIComponent(slug)}`, 'DELETE')
}
