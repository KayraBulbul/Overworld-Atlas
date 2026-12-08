import { useQuery } from '@tanstack/react-query'
import { ApiError } from '../../api/client'
import {
  fetchEventBySlug,
  fetchEvents,
  type FetchEventsParams,
} from './eventsApi'

export function eventsQueryKey(params: FetchEventsParams) {
  return [
    'events',
    'list',
    {
      status: params.status ?? 'upcoming',
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 12,
    },
  ] as const
}

export function eventDetailQueryKey(slug: string) {
  return ['events', 'detail', slug] as const
}

export function useEvents(params: FetchEventsParams = {}) {
  return useQuery({
    queryKey: eventsQueryKey(params),
    queryFn: ({ signal }) => fetchEvents(params, signal),
    staleTime: 30_000,
    retry: 1,
  })
}

export function useEvent(slug: string) {
  return useQuery({
    queryKey: eventDetailQueryKey(slug),
    queryFn: ({ signal }) => fetchEventBySlug(slug, signal),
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
