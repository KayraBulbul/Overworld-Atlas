import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import { useCacheMutation } from '../../api/useCacheMutation'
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

const eventListKeys = [['events', 'list'], accountEventsQueryKey]

function eventDetailQueryKey(slug: string) {
  return ['events', 'detail', slug]
}

export function useEvents({
  status = 'upcoming',
  page = 1,
  pageSize = 12,
}: FetchEventsParams = {}) {
  const params = { status, page, pageSize }

  return useQuery({
    queryKey: ['events', 'list', params],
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
      const match = queryClient
        .getQueriesData<EventsPage>({ queryKey: ['events', 'list'] })
        .flatMap(([, page]) => page?.events ?? [])
        .find((event) => event.slug === slug)
      return match && { ...match, updatedAt: null }
    },
  })
}

function useSaveEvent(
  save: (payload: EventWritePayload) => Promise<EventDetail>,
) {
  return useCacheMutation(save, eventListKeys, (queryClient, saved) =>
    queryClient.setQueryData(eventDetailQueryKey(saved.slug), saved),
  )
}

export function useCreateEvent() {
  return useSaveEvent(createEvent)
}

export function useUpdateEvent(slug: string) {
  return useSaveEvent((payload) => updateEvent(slug, payload))
}

export function useDeleteEvent() {
  return useCacheMutation(deleteEvent, eventListKeys, (queryClient, _, slug) =>
    queryClient.removeQueries({ queryKey: eventDetailQueryKey(slug) }),
  )
}
