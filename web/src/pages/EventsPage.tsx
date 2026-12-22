import { Link, useSearchParams } from 'react-router-dom'
import { formatEventShortDate, formatEventTimeRange } from '../api/dateTime'
import { ArchiveEmpty } from '../components/content/ArchiveEmpty'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { PaginationNav } from '../components/content/PaginationNav'
import { useAuth } from '../features/auth/authContext'
import type { EventStatus } from '../features/events/eventsApi'
import { useEvents } from '../features/events/useEvents'
import { parsePageParam } from '../api/pageParam'

export function EventsPage() {
  const { user } = useAuth()
  const [searchParams, setSearchParams] = useSearchParams()
  const upcomingPage = parsePageParam(searchParams.get('upcoming_page'))
  const pastPage = parsePageParam(searchParams.get('past_page'))

  const ongoingQuery = useEvents({ status: 'ongoing' })
  const upcomingQuery = useEvents({ page: upcomingPage })
  const pastQuery = useEvents({ status: 'past', page: pastPage })

  function updateSectionPage(paramName: string, nextPage: number) {
    const next = new URLSearchParams(searchParams)
    if (nextPage > 1) {
      next.set(paramName, String(nextPage))
    } else {
      next.delete(paramName)
    }
    setSearchParams(next, { preventScrollReset: true })
  }

  return (
    <>
      <PageMasthead
        title="Plans worth logging in for"
        description="Upcoming expeditions and project nights, followed by a record of recent gatherings."
      />
      <div className="page-shell page-content events-archive">
        {user?.canAuthor ? (
          <div className="archive-action-bar">
            <Link className="primary-button" to="/events/new">
              Schedule an event
            </Link>
          </div>
        ) : null}
        {ongoingQuery.data?.events.length ? (
          <EventSection
            id="ongoing-events"
            title="Happening now"
            status="ongoing"
            query={ongoingQuery}
          />
        ) : null}

        <EventSection
          id="upcoming-events"
          title="Upcoming events"
          status="upcoming"
          query={upcomingQuery}
          emptyMessage="No upcoming events are currently scheduled."
          onPageChange={(nextPage) =>
            updateSectionPage('upcoming_page', nextPage)
          }
        />

        <EventSection
          id="past-events"
          title="Past events"
          status="past"
          query={pastQuery}
          emptyMessage="No past events have been recorded in the archive yet."
          onPageChange={(nextPage) => updateSectionPage('past_page', nextPage)}
        />
      </div>
    </>
  )
}

type EventSectionProps = {
  id: string
  title: string
  status: EventStatus
  query: ReturnType<typeof useEvents>
  emptyMessage?: string
  onPageChange?: (nextPage: number) => void
}

function EventSection({
  id,
  title,
  status,
  query,
  emptyMessage = '',
  onPageChange,
}: EventSectionProps) {
  const { data } = query
  const totalCount = data?.totalItems ?? 0
  const events = data?.events ?? []

  return (
    <section className="event-group" aria-labelledby={id}>
      <div className="event-group-title">
        <h2 id={id}>{title}</h2>
        <span>{String(totalCount).padStart(2, '0')}</span>
      </div>

      {query.isPending ? (
        <ContentState
          kind="loading"
          title={`Loading ${title.toLowerCase()}`}
          message="Checking the Overworld Atlas calendar."
        />
      ) : query.isError && !data ? (
        <ContentState
          kind="error"
          title={`Unable to load ${title.toLowerCase()}`}
          message="We could not retrieve these events right now. Please try again."
          actionLabel="Try again"
          onAction={() => void query.refetch()}
        />
      ) : events.length === 0 && data && data.page > 1 && onPageChange ? (
        <ArchiveEmpty
          eyebrow="Calendar status"
          title={`Page ${data.page} is out of range`}
          message="There are no events listed on this page. Return to the first page."
          actionLabel="Return to page 1"
          onAction={() => onPageChange(1)}
        />
      ) : events.length === 0 ? (
        <ArchiveEmpty
          eyebrow="Calendar status"
          title="Nothing listed"
          message={emptyMessage}
        />
      ) : (
        <>
          <div className="event-archive-list">
            {events.map((event) => (
              <article
                className="event-archive-entry"
                data-testid={`event-entry-${status}`}
                key={event.slug}
              >
                <time dateTime={event.startDate}>
                  <strong>{formatEventShortDate(event.startDate)}</strong>
                  <span>
                    {formatEventTimeRange(event.startDate, event.endDate)}
                  </span>
                </time>
                <div>
                  <h3>
                    <Link
                      className="editorial-heading-link"
                      to={`/events/${encodeURIComponent(event.slug)}`}
                    >
                      {event.title}
                    </Link>
                  </h3>
                  <p>{event.description}</p>
                  <Link
                    className="read-more-link"
                    to={`/events/${encodeURIComponent(event.slug)}`}
                  >
                    View event details <span aria-hidden="true">-&gt;</span>
                  </Link>
                </div>
                <p>
                  Organised by <strong>{event.organiser.username}</strong>
                </p>
              </article>
            ))}
          </div>

          {data && onPageChange ? (
            <PaginationNav
              meta={data}
              onPageChange={onPageChange}
              label={`${title} pagination`}
            />
          ) : null}
        </>
      )}
    </section>
  )
}
