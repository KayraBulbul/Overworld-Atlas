import {
  fetchApiJson,
  isRecord,
  parsePaginationMeta,
  parsePlayerProfile,
  readNullableIsoString,
  readRequiredIsoString,
  readRequiredString,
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

function readEventStatus(value: unknown, context: string): EventStatus {
  if (value === 'upcoming' || value === 'ongoing' || value === 'past') {
    return value
  }
  throw new Error(`Invalid status in ${context}.`)
}

function parseEventSummary(value: unknown, context: string): EventSummary {
  if (!isRecord(value)) {
    throw new Error(`Invalid event in ${context}.`)
  }

  return {
    slug: readRequiredString(value.slug, 'slug', context),
    title: readRequiredString(value.title, 'title', context),
    description: readRequiredString(value.description, 'description', context),
    organiser: parsePlayerProfile(value.organiser, context),
    startDate: readRequiredIsoString(value.start_date, 'start_date', context),
    endDate: readNullableIsoString(value.end_date, 'end_date', context),
    publishedAt: readNullableIsoString(
      value.published_at,
      'published_at',
      context,
    ),
    status: readEventStatus(value.status, context),
  }
}

export function parseEventsPage(value: unknown): EventsPage {
  if (!isRecord(value)) {
    throw new Error('Invalid events page response.')
  }

  if (!Array.isArray(value.events)) {
    throw new Error('Invalid events array in events page response.')
  }

  const status = readEventStatus(value.status, 'events page response')
  const events = value.events.map((entry) =>
    parseEventSummary(entry, 'events page response'),
  )
  const meta = parsePaginationMeta(value, 'events page response')

  return {
    status,
    events,
    ...meta,
  }
}

export function parseEventDetail(value: unknown): EventDetail {
  if (!isRecord(value)) {
    throw new Error('Invalid event detail response.')
  }

  const summary = parseEventSummary(value, 'event detail response')
  const updatedAt = readNullableIsoString(
    value.updated_at,
    'updated_at',
    'event detail response',
  )

  return {
    ...summary,
    updatedAt,
  }
}

export async function fetchEvents(
  { status = 'upcoming', page = 1, pageSize = 12 }: FetchEventsParams = {},
  signal?: AbortSignal,
): Promise<EventsPage> {
  const params = new URLSearchParams({
    status,
    page: String(page),
    page_size: String(pageSize),
  })

  const payload = await fetchApiJson(`/events?${params.toString()}`, signal)
  return parseEventsPage(payload)
}

export async function fetchEventBySlug(
  slug: string,
  signal?: AbortSignal,
): Promise<EventDetail> {
  const payload = await fetchApiJson(
    `/events/${encodeURIComponent(slug)}`,
    signal,
  )
  return parseEventDetail(payload)
}
