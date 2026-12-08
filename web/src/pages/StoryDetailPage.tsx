import { Link, useParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { formatStoryDate } from '../api/dateTime'
import { ContentState } from '../components/content/ContentState'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { useStory } from '../features/stories/useStories'
import { tw } from '../styles/tailwindStyles'

function splitParagraphs(body: string) {
  return body
    .split(/\n{2,}/)
    .map((paragraph) => paragraph.trim())
    .filter((paragraph) => paragraph.length > 0)
}

export function StoryDetailPage() {
  const { slug = '' } = useParams()
  const storyQuery = useStory(slug)
  const isNotFound =
    storyQuery.error instanceof ApiError && storyQuery.error.status === 404

  return (
    <section className={tw('page-shell page-content')} aria-label="Story">
      <Link className={tw('detail-back-link')} to="/stories">
        <span aria-hidden="true">&lt;-</span> Back to stories
      </Link>

      {storyQuery.isPending ? (
        <ContentState
          kind="loading"
          title="Loading story"
          message="Retrieving this entry from the Overworld Atlas archive."
        />
      ) : isNotFound && !storyQuery.data ? (
        <div className={tw('archive-empty')} role="status">
          <p className={tw('eyebrow')}>404 / Not found</p>
          <strong>Story not found</strong>
          <p>
            This story does not exist or is not currently published in the
            public archive.
          </p>
          <Link className={tw('text-link')} to="/stories">
            Return to the story archive
          </Link>
        </div>
      ) : storyQuery.isError && !storyQuery.data ? (
        <ContentState
          kind="error"
          title="Unable to load story"
          message="We could not retrieve this story right now. Please try again."
          actionLabel="Try again"
          onAction={() => void storyQuery.refetch()}
        />
      ) : (
        <article className={tw('detail-article')}>
          <header className={tw('detail-header')}>
            <p className={tw('eyebrow')}>
              Field note /{' '}
              {storyQuery.data.publishedAt ? (
                <time dateTime={storyQuery.data.publishedAt}>
                  {formatStoryDate(storyQuery.data.publishedAt)}
                </time>
              ) : (
                <span>{formatStoryDate(storyQuery.data.publishedAt)}</span>
              )}
            </p>
            <h1>{storyQuery.data.title}</h1>
            <div className={tw('detail-meta-bar')}>
              <div className={tw('detail-person')}>
                <PlayerHead uuid={storyQuery.data.author.minecraftId} />
                <div>
                  <span>Written by</span>
                  <strong>{storyQuery.data.author.username}</strong>
                </div>
              </div>
            </div>
          </header>

          {storyQuery.data.excerpt ? (
            <p className={tw('detail-excerpt')}>{storyQuery.data.excerpt}</p>
          ) : null}

          <div className={tw('detail-body')}>
            {splitParagraphs(storyQuery.data.body).map((paragraph, index) => (
              <p key={index}>{paragraph}</p>
            ))}
          </div>
        </article>
      )}
    </section>
  )
}
