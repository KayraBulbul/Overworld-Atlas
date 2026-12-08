import { useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { resolveSecureBlueMapUrl } from '../api/blueMap'
import {
  formatEventShortDate,
  formatEventTimeRange,
  formatStoryDate,
} from '../api/dateTime'
import { BlueMapFrame } from '../components/content/BlueMapFrame'
import { ContentState } from '../components/content/ContentState'
import { MapPreview } from '../components/content/MapPreview'
import { CopyServerAddressButton } from '../components/server/CopyServerAddressButton'
import { screenshots, siteContent } from '../content/siteContent'
import { useAccessPreview } from '../features/access/accessContext'
import { useEvents } from '../features/events/useEvents'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { getServerStatusPresentation } from '../features/server-status/serverStatusPresentation'
import { useServerStatus } from '../features/server-status/useServerStatus'
import { prefetchStory, useStories } from '../features/stories/useStories'

type HomePageProps = {
  blueMapUrl?: string
}

export function HomePage({
  blueMapUrl = import.meta.env.VITE_BLUEMAP_URL,
}: HomePageProps = {}) {
  const queryClient = useQueryClient()
  const { openJoinPreview } = useAccessPreview()
  const liveMapUrl = resolveSecureBlueMapUrl(blueMapUrl)
  const [isLiveMapActive, setIsLiveMapActive] = useState(false)
  const statusQuery = useServerStatus()
  const storiesQuery = useStories({ page: 1, pageSize: 3 })
  const nextEventQuery = useEvents({
    status: 'upcoming',
    page: 1,
    pageSize: 1,
  })

  const status = getServerStatusPresentation(
    statusQuery.data,
    statusQuery.isPending
      ? 'loading'
      : statusQuery.isError && !statusQuery.data
        ? 'error'
        : 'success',
  )
  const onlinePlayers = status.confirmedPlayers.slice(0, 4)
  const recentStories = storiesQuery.data?.stories ?? []
  const featuredEvent = nextEventQuery.data?.events[0] ?? null

  return (
    <div>
      <section
        className="home-hero page-shell"
        id="home"
        aria-labelledby="home-title"
      >
        <div className="hero-copy">
          <p className="eyebrow">
            <span
              className="status-pip"
              data-state={status.tone}
              aria-hidden="true"
            />
            {status.statusLabel}
          </p>
          <h1 id="home-title">
            A world shaped by <em>the people who play it.</em>
          </h1>
          <p className="hero-intro">{siteContent.server.description}</p>
          <div className="hero-actions">
            <CopyServerAddressButton address={siteContent.server.address} />
            <button
              className="button-secondary"
              type="button"
              onClick={openJoinPreview}
            >
              Request Access
            </button>
          </div>
          {status.statusDetail ? (
            <p className="server-status-detail">{status.statusDetail}</p>
          ) : null}
        </div>

        <div
          className="hero-settlement"
          aria-labelledby="featured-settlement-title"
        >
          <div className="settlement-visual">
            <img
              className="settlement-image"
              src={siteContent.settlement.imageSrc}
              srcSet={siteContent.settlement.imageSrcSet}
              sizes={siteContent.settlement.imageSizes}
              width={siteContent.settlement.imageWidth}
              height={siteContent.settlement.imageHeight}
              fetchPriority="high"
              decoding="async"
              alt={siteContent.settlement.imageAlt}
            />
            <span
              className="settlement-corner corner-left"
              aria-hidden="true"
            />
            <span
              className="settlement-corner corner-right"
              aria-hidden="true"
            />
          </div>
          <div className="settlement-copy">
            <p className="eyebrow">Featured settlement</p>
            <div>
              <h2 id="featured-settlement-title">
                {siteContent.settlement.name}
              </h2>
              <span>{siteContent.settlement.coordinates}</span>
            </div>
          </div>
          <div className="settlement-frame-note">
            <span>{siteContent.settlement.description}</span>
            <strong>{siteContent.settlement.dimension}</strong>
          </div>
        </div>
      </section>

      <section
        className="home-section players-section"
        aria-labelledby="players-title"
      >
        <div className="page-shell">
          <div className="players-strip-heading" id="players">
            <p>Live from the server</p>
            <h2 id="players-title">{status.playerHeading}</h2>
          </div>
          <div
            className="player-preview-grid"
            aria-busy={statusQuery.isPending ? true : undefined}
          >
            {onlinePlayers.map((player) => (
              <article
                className="player-preview"
                data-testid="player-preview"
                key={player.username}
              >
                <PlayerHead uuid={player.uuid} />
                <div>
                  <h3>{player.username}</h3>
                  <p>Online now</p>
                </div>
              </article>
            ))}
            {onlinePlayers.length === 0 ? (
              <p className="player-status-message">{status.playerMessage}</p>
            ) : null}
          </div>
          <Link className="players-strip-link" to="/players">
            View player directory <span aria-hidden="true">-&gt;</span>
          </Link>
        </div>
      </section>

      <section className="home-section map-section" aria-labelledby="map-title">
        <div className="page-shell">
          <SectionHeading
            eyebrow="World survey"
            title="Explore the known world"
            description={
              liveMapUrl
                ? 'Load the live 3D BlueMap right here on demand, or open the full world survey.'
                : 'A static atlas preview reserves this space for the secure BlueMap integration.'
            }
            titleId="map-title"
            anchorId="map"
          />
          <div className="map-window">
            <div className="map-window-toolbar">
              <span className="map-window-title">
                <span aria-hidden="true" />
                {liveMapUrl && isLiveMapActive
                  ? 'Overworld Atlas live BlueMap'
                  : 'Overworld Atlas world map'}
              </span>
              {liveMapUrl && isLiveMapActive ? (
                <button
                  className="map-window-action"
                  type="button"
                  onClick={() => setIsLiveMapActive(false)}
                >
                  Close preview
                </button>
              ) : (
                <div className="map-window-controls" aria-hidden="true">
                  <span>-</span>
                  <span>o</span>
                  <span>+</span>
                </div>
              )}
            </div>
            {liveMapUrl ? (
              isLiveMapActive ? (
                <BlueMapFrame src={liveMapUrl} variant="embedded" />
              ) : (
                <div className="map-preview-stage">
                  <MapPreview
                    ariaLabel="Stylised atlas preview with rivers, routes, and settlement markers"
                    scaleLabel={null}
                  />
                  <div className="map-launch-overlay">
                    <div className="map-launch-card">
                      <p className="eyebrow">Live 3D BlueMap</p>
                      <button
                        className="map-launch-button"
                        type="button"
                        onClick={() => setIsLiveMapActive(true)}
                      >
                        Load interactive map
                      </button>
                      <p className="map-launch-note">
                        Loads on demand to keep the home page fast.
                      </p>
                    </div>
                  </div>
                </div>
              )
            ) : (
              <MapPreview ariaLabel="Stylised placeholder map with rivers, routes, and settlement markers" />
            )}
            <div className="map-window-footer">
              <span>
                {liveMapUrl
                  ? isLiveMapActive
                    ? 'Live BlueMap active'
                    : 'Live 3D BlueMap · Click to load inline'
                  : 'Static atlas preview / Not live'}
              </span>
              <Link to="/map">
                Explore the full world <span aria-hidden="true">-&gt;</span>
              </Link>
            </div>
          </div>
        </div>
      </section>

      <div className="community-section">
        <div className="page-shell community-grid">
          <section
            className="home-section stories-section"
            aria-labelledby="stories-title"
          >
            <div className="story-ledger-heading" id="stories">
              <div>
                <p className="eyebrow">From the archive</p>
                <h2 id="stories-title">Recent stories</h2>
              </div>
              <Link to="/stories">
                Read the archive <span aria-hidden="true">-&gt;</span>
              </Link>
            </div>
            <div
              className="story-ledger"
              aria-busy={storiesQuery.isPending ? true : undefined}
            >
              {storiesQuery.isPending ? (
                <p className="home-feed-empty">
                  Loading recent stories from the archive...
                </p>
              ) : storiesQuery.isError && !storiesQuery.data ? (
                <ContentState
                  kind="error"
                  title="Stories unavailable"
                  message="We could not load recent stories right now."
                  actionLabel="Try again"
                  onAction={() => void storiesQuery.refetch()}
                />
              ) : recentStories.length === 0 ? (
                <p className="home-feed-empty">
                  No stories have been published yet.
                </p>
              ) : (
                recentStories.map((story, index) => (
                  <article
                    className="story-ledger-entry"
                    data-testid="home-story-entry"
                    key={story.slug}
                  >
                    <span className="story-number">
                      {String(index + 1).padStart(2, '0')}
                    </span>
                    <div>
                      <p className="story-meta">
                        Archive entry /{' '}
                        <time dateTime={story.publishedAt ?? undefined}>
                          {formatStoryDate(story.publishedAt)}
                        </time>
                      </p>
                      <h3>
                        <Link
                          className="editorial-heading-link"
                          to={`/stories/${encodeURIComponent(story.slug)}`}
                          onMouseEnter={() =>
                            prefetchStory(queryClient, story.slug)
                          }
                          onFocus={() => prefetchStory(queryClient, story.slug)}
                        >
                          {story.title}
                        </Link>
                      </h3>
                      <p>{story.excerpt}</p>
                    </div>
                    <p className="story-author">
                      <span aria-hidden="true">
                        {story.author.username.charAt(0)}
                      </span>
                      By {story.author.username}
                    </p>
                  </article>
                ))
              )}
            </div>
          </section>

          <section
            className="home-section events-section"
            aria-labelledby="events-title"
          >
            <article className="featured-event" id="events">
              <div
                className="featured-event-inner"
                aria-busy={nextEventQuery.isPending ? true : undefined}
              >
                <p className="eyebrow">Next on the calendar</p>
                {nextEventQuery.isPending ? (
                  <>
                    <h2 id="events-title">Checking the calendar</h2>
                    <p className="featured-event-description">
                      Loading the next scheduled community event...
                    </p>
                    <Link className="featured-event-link" to="/events">
                      View event calendar
                    </Link>
                  </>
                ) : nextEventQuery.isError && !nextEventQuery.data ? (
                  <>
                    <h2 id="events-title">Calendar unavailable</h2>
                    <p className="featured-event-description">
                      We could not load upcoming events right now.
                    </p>
                    <button
                      className="content-state-action"
                      type="button"
                      onClick={() => void nextEventQuery.refetch()}
                    >
                      Try again
                    </button>
                  </>
                ) : featuredEvent ? (
                  <>
                    <h2 id="events-title">{featuredEvent.title}</h2>
                    <time
                      className="featured-event-date"
                      dateTime={featuredEvent.startDate}
                    >
                      <strong>
                        {formatEventShortDate(featuredEvent.startDate)}
                      </strong>
                      <span>
                        {formatEventTimeRange(
                          featuredEvent.startDate,
                          featuredEvent.endDate,
                        )}
                      </span>
                    </time>
                    <p className="featured-event-description">
                      {featuredEvent.description}
                    </p>
                    <p className="featured-event-organiser">
                      <span aria-hidden="true">
                        {featuredEvent.organiser.username.charAt(0)}
                      </span>
                      Organised by {featuredEvent.organiser.username}
                    </p>
                    <Link
                      className="featured-event-link"
                      to={`/events/${encodeURIComponent(featuredEvent.slug)}`}
                    >
                      View event details
                    </Link>
                  </>
                ) : (
                  <>
                    <h2 id="events-title">No upcoming events</h2>
                    <p className="featured-event-description">
                      Nothing is currently scheduled on the community calendar.
                    </p>
                    <Link className="featured-event-link" to="/events">
                      Browse the archive
                    </Link>
                  </>
                )}
              </div>
            </article>
          </section>
        </div>
      </div>

      <section
        className="home-section screenshots-section"
        aria-labelledby="screenshots-title"
      >
        <div className="page-shell">
          <SectionHeading
            eyebrow="From the archive"
            title="Recent screenshots"
            description="Replaceable views from around the server, ready for the managed gallery in Phase 7."
            linkTo="/screenshots"
            linkLabel="Open the gallery"
            titleId="screenshots-title"
            anchorId="screenshots"
          />
          <div className="screenshot-preview-grid">
            {screenshots.slice(0, 4).map((screenshot) => (
              <article className="screenshot-preview" key={screenshot.id}>
                <div
                  className="screenshot-artwork"
                  data-tone={screenshot.tone}
                  role="img"
                  aria-label={screenshot.alt}
                />
                <div>
                  <h3>{screenshot.title}</h3>
                  <p>
                    {screenshot.contributor} /{' '}
                    <time dateTime={screenshot.capturedAt}>
                      {screenshot.dateLabel}
                    </time>
                  </p>
                </div>
              </article>
            ))}
          </div>
        </div>
      </section>
    </div>
  )
}

type SectionHeadingProps = {
  eyebrow: string
  title: string
  description: string
  linkTo?: string
  linkLabel?: string
  titleId: string
  anchorId: string
}

function SectionHeading({
  eyebrow,
  title,
  description,
  linkTo,
  linkLabel,
  titleId,
  anchorId,
}: SectionHeadingProps) {
  return (
    <div className="section-heading" id={anchorId}>
      <div>
        <p className="eyebrow">{eyebrow}</p>
        <h2 id={titleId}>{title}</h2>
      </div>
      <p>{description}</p>
      {linkTo && linkLabel ? (
        <Link className="section-link" to={linkTo}>
          {linkLabel}
          <span aria-hidden="true">-&gt;</span>
        </Link>
      ) : null}
    </div>
  )
}
