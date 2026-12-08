import { Link, useParams } from 'react-router-dom'
import { formatEventFullDate, formatEventTimeRange } from '../api/dateTime'
import { DetailShell, splitParagraphs } from '../components/content/DetailShell'
import { useEvent } from '../features/events/useEvents'
import { PlayerHead } from '../features/server-status/PlayerHead'

const statusLabels = {
  upcoming: 'Upcoming',
  ongoing: 'Ongoing now',
  past: 'Past event',
} as const

export function EventDetailPage() {
  const { slug = '' } = useParams()
  const eventQuery = useEvent(slug)

  return (
    <DetailShell
      ariaLabel="Event"
      backTo="/events"
      backLabel="Back to events"
      loadingTitle="Loading event"
      loadingMessage="Retrieving event details from the community calendar."
      notFoundTitle="Event not found"
      notFoundMessage="This event does not exist or is not currently published on the public calendar."
      notFoundLinkLabel="Return to the event calendar"
      errorTitle="Unable to load event"
      errorMessage="We could not retrieve this event right now. Please try again."
      query={eventQuery}
    >
      {(event) => (
        <article className="detail-article">
          <header className="detail-header">
            <p className="eyebrow">
              {event.isPublished === false ? (
                <>
                  <span className="publish-badge" data-published={false}>
                    Draft
                  </span>{' '}
                </>
              ) : null}
              <span className="event-status-badge" data-status={event.status}>
                {statusLabels[event.status]}
              </span>
            </p>
            <h1>{event.title}</h1>
            <div className="detail-meta-bar">
              <div className="detail-person">
                <PlayerHead uuid={event.organiser.minecraftId} />
                <div>
                  <span>Organised by</span>
                  <strong>{event.organiser.username}</strong>
                </div>
              </div>
              {event.canManage ? (
                <Link
                  className="secondary-button"
                  to={`/events/${encodeURIComponent(event.slug)}/edit`}
                >
                  Edit event
                </Link>
              ) : null}
            </div>
          </header>

          <time className="detail-schedule" dateTime={event.startDate}>
            <strong>{formatEventFullDate(event.startDate)}</strong>
            <span>
              {formatEventTimeRange(event.startDate, event.endDate)}{' '}
              (Australia/Melbourne)
            </span>
          </time>

          <div className="detail-body">
            {splitParagraphs(event.description).map((paragraph, index) => (
              <p key={index}>{paragraph}</p>
            ))}
          </div>
        </article>
      )}
    </DetailShell>
  )
}
