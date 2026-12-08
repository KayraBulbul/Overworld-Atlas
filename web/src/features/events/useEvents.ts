import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { accountEventsQueryKey } from '../auth/useAuth'
import {
  createEvent,
  deleteEvent,
  fetchEventBySlug,
  fetchEvents,
  updateEvent,
  type EventDetail,
  type EventsPage,
  type EventWritePayload,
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
    placeholderData: keepPreviousData,
  })
}

export function useEvent(slug: string) {
  const queryClient = useQueryClient()

  return useQuery<EventDetail>({
    queryKey: eventDetailQueryKey(slug),
    queryFn: ({ signal }) => fetchEventBySlug(slug, signal),
    enabled: slug.length > 0,
    placeholderData: () => {
      const lists = queryClient.getQueriesData<EventsPage>({
        queryKey: ['events', 'list'],
      })
      for (const [, page] of lists) {
        const match = page?.events.find((event) => event.slug === slug)
        if (match) {
          return { ...match, updatedAt: null }
        }
      }
      return undefined
    },
  })
}

export function useCreateEvent() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: EventWritePayload) => createEvent(payload),
    onSuccess: (created) => {
      queryClient.setQueryData(eventDetailQueryKey(created.slug), created)
      void queryClient.invalidateQueries({ queryKey: ['events', 'list'] })
      void queryClient.invalidateQueries({ queryKey: accountEventsQueryKey })
    },
  })
}

export function useUpdateEvent(slug: string) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: EventWritePayload) => updateEvent(slug, payload),
    onSuccess: (updated) => {
      queryClient.setQueryData(eventDetailQueryKey(updated.slug), updated)
      void queryClient.invalidateQueries({ queryKey: ['events', 'list'] })
      void queryClient.invalidateQueries({ queryKey: accountEventsQueryKey })
    },
  })
}

export function useDeleteEvent() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (slug: string) => deleteEvent(slug),
    onSuccess: (_, slug) => {
      queryClient.removeQueries({ queryKey: eventDetailQueryKey(slug) })
      void queryClient.invalidateQueries({ queryKey: ['events', 'list'] })
      void queryClient.invalidateQueries({ queryKey: accountEventsQueryKey })
    },
  })
}
