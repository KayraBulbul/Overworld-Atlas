import { Link, useParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { formatEventFullDate, formatEventTimeRange } from '../api/dateTime'
import { ContentState } from '../components/content/ContentState'
import { useEvent } from '../features/events/useEvents'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { tw } from '../styles/tailwindStyles'

const statusLabels = {
  upcoming: 'Upcoming',
  ongoing: 'Ongoing now',
  past: 'Past event',
} as const

function splitParagraphs(text: string) {
  return text
    .split(/\n{2,}/)
    .map((paragraph) => paragraph.trim())
    .filter((paragraph) => paragraph.length > 0)
}

export function EventDetailPage() {
  const { slug = '' } = useParams()
  const eventQuery = useEvent(slug)
  const isNotFound =
    eventQuery.error instanceof ApiError && eventQuery.error.status === 404

  return (
    <section className={tw('page-shell page-content')} aria-label="Event">
      <Link className={tw('detail-back-link')} to="/events">
        <span aria-hidden="true">&lt;-</span> Back to events
      </Link>

      {eventQuery.isPending ? (
        <ContentState
          kind="loading"
          title="Loading event"
          message="Retrieving event details from the community calendar."
        />
      ) : isNotFound && !eventQuery.data ? (
        <div className={tw('archive-empty')} role="status">
          <p className={tw('eyebrow')}>404 / Not found</p>
          <strong>Event not found</strong>
          <p>
            This event does not exist or is not currently published on the
            public calendar.
          </p>
          <Link className={tw('text-link')} to="/events">
            Return to the event calendar
          </Link>
        </div>
      ) : eventQuery.isError && !eventQuery.data ? (
        <ContentState
          kind="error"
          title="Unable to load event"
          message="We could not retrieve this event right now. Please try again."
          actionLabel="Try again"
          onAction={() => void eventQuery.refetch()}
        />
      ) : (
        <article className={tw('detail-article')}>
          <header className={tw('detail-header')}>
            <p className={tw('eyebrow')}>
              <span
                className={tw('event-status-badge')}
                data-status={eventQuery.data.status}
              >
                {statusLabels[eventQuery.data.status]}
              </span>
            </p>
            <h1>{eventQuery.data.title}</h1>
            <div className={tw('detail-meta-bar')}>
              <div className={tw('detail-person')}>
                <PlayerHead uuid={eventQuery.data.organiser.minecraftId} />
                <div>
                  <span>Organised by</span>
                  <strong>{eventQuery.data.organiser.username}</strong>
                </div>
              </div>
            </div>
          </header>

          <time
            className={tw('detail-schedule')}
            dateTime={eventQuery.data.startDate}
          >
            <strong>{formatEventFullDate(eventQuery.data.startDate)}</strong>
            <span>
              {formatEventTimeRange(
                eventQuery.data.startDate,
                eventQuery.data.endDate,
              )}{' '}
              (Australia/Melbourne)
            </span>
          </time>

          <div className={tw('detail-body')}>
            {splitParagraphs(eventQuery.data.description).map(
              (paragraph, index) => (
                <p key={index}>{paragraph}</p>
              ),
            )}
          </div>
        </article>
      )}
    </section>
  )
}
