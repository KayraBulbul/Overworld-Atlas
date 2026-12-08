import { Link, useSearchParams } from 'react-router-dom'
import { formatEventShortDate, formatEventTimeRange } from '../api/dateTime'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { PaginationNav } from '../components/content/PaginationNav'
import { useAuth } from '../features/auth/authContext'
import type {
  EventStatus,
  EventsPage as EventsPageData,
} from '../features/events/eventsApi'
import { useEvents } from '../features/events/useEvents'
import { parsePageParam } from '../api/pageParam'

const eventsPageSize = 12

export function EventsPage() {
  const { user } = useAuth()
  const [searchParams, setSearchParams] = useSearchParams()
  const upcomingPage = parsePageParam(searchParams.get('upcoming_page'))
  const pastPage = parsePageParam(searchParams.get('past_page'))

  const ongoingQuery = useEvents({
    status: 'ongoing',
    page: 1,
    pageSize: eventsPageSize,
  })
  const upcomingQuery = useEvents({
    status: 'upcoming',
    page: upcomingPage,
    pageSize: eventsPageSize,
  })
  const pastQuery = useEvents({
    status: 'past',
    page: pastPage,
    pageSize: eventsPageSize,
  })

  function updateSectionPage(paramName: string, nextPage: number) {
    const next = new URLSearchParams(searchParams)
    if (nextPage > 1) {
      next.set(paramName, String(nextPage))
    } else {
      next.delete(paramName)
    }
    setSearchParams(next, { preventScrollReset: true })
  }

  const hasOngoing = (ongoingQuery.data?.events.length ?? 0) > 0

  return (
    <>
      <PageMasthead
        index="04"
        eyebrow="Community calendar"
        title="Plans worth logging in for"
        description="Upcoming expeditions and project nights, followed by a record of recent gatherings."
        note="All event times are displayed in Australia/Melbourne time (AEST/AEDT)."
      />
      <div className="page-shell page-content events-archive">
        {user?.canAuthor ? (
          <div className="archive-action-bar">
            <Link className="primary-button" to="/events/new">
              Schedule an event
            </Link>
          </div>
        ) : null}
        {hasOngoing && ongoingQuery.data ? (
          <EventSection
            id="ongoing-events"
            title="Happening now"
            status="ongoing"
            isPending={false}
            isError={false}
            data={ongoingQuery.data}
            emptyMessage="No events are currently in progress."
            onRetry={() => void ongoingQuery.refetch()}
          />
        ) : null}

        <EventSection
          id="upcoming-events"
          title="Upcoming events"
          status="upcoming"
          isPending={upcomingQuery.isPending}
          isError={upcomingQuery.isError}
          data={upcomingQuery.data}
          emptyMessage="No upcoming events are currently scheduled."
          onRetry={() => void upcomingQuery.refetch()}
          onPageChange={(nextPage) =>
            updateSectionPage('upcoming_page', nextPage)
          }
        />

        <EventSection
          id="past-events"
          title="Past events"
          status="past"
          isPending={pastQuery.isPending}
          isError={pastQuery.isError}
          data={pastQuery.data}
          emptyMessage="No past events have been recorded in the archive yet."
          onRetry={() => void pastQuery.refetch()}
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
  isPending: boolean
  isError: boolean
  data: EventsPageData | undefined
  emptyMessage: string
  onRetry: () => void
  onPageChange?: (nextPage: number) => void
}

function EventSection({
  id,
  title,
  status,
  isPending,
  isError,
  data,
  emptyMessage,
  onRetry,
  onPageChange,
}: EventSectionProps) {
  const totalCount = data?.totalItems ?? 0
  const events = data?.events ?? []

  return (
    <section className="event-group" aria-labelledby={id}>
      <div className="event-group-title">
        <h2 id={id}>{title}</h2>
        <span>{String(totalCount).padStart(2, '0')}</span>
      </div>

      {isPending ? (
        <ContentState
          kind="loading"
          title={`Loading ${title.toLowerCase()}`}
          message="Checking the Overworld Atlas calendar."
        />
      ) : isError && !data ? (
        <ContentState
          kind="error"
          title={`Unable to load ${title.toLowerCase()}`}
          message="We could not retrieve these events right now. Please try again."
          actionLabel="Try again"
          onAction={onRetry}
        />
      ) : events.length === 0 && data && data.page > 1 && onPageChange ? (
        <div className="archive-empty" role="status">
          <p className="eyebrow">Calendar status</p>
          <strong>Page {data.page} is out of range</strong>
          <p>
            There are no events listed on this page. Return to the first page.
          </p>
          <button
            className="content-state-action"
            type="button"
            onClick={() => onPageChange(1)}
          >
            Return to page 1
          </button>
        </div>
      ) : events.length === 0 ? (
        <div className="archive-empty" role="status">
          <p className="eyebrow">Calendar status</p>
          <strong>Nothing listed</strong>
          <p>{emptyMessage}</p>
        </div>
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
