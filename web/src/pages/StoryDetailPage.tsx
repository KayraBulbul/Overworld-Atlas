import { Link, useParams } from 'react-router-dom'
import { formatStoryDate } from '../api/dateTime'
import { DetailShell, splitParagraphs } from '../components/content/DetailShell'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { useStory } from '../features/stories/useStories'

export function StoryDetailPage() {
  const { slug = '' } = useParams()
  const storyQuery = useStory(slug)

  return (
    <DetailShell
      ariaLabel="Story"
      backTo="/stories"
      backLabel="Back to stories"
      loadingTitle="Loading story"
      loadingMessage="Retrieving this entry from the Overworld Atlas archive."
      notFoundTitle="Story not found"
      notFoundMessage="This story does not exist or is not currently published in the public archive."
      notFoundLinkLabel="Return to the story archive"
      errorTitle="Unable to load story"
      errorMessage="We could not retrieve this story right now. Please try again."
      query={storyQuery}
    >
      {(story) => (
        <article className="detail-article">
          <header className="detail-header">
            <p className="eyebrow">
              {story.isPublished === false ? (
                <>
                  <span className="publish-badge" data-published={false}>
                    Draft
                  </span>{' '}
                  /{' '}
                </>
              ) : null}
              Field note /{' '}
              <time dateTime={story.publishedAt ?? undefined}>
                {formatStoryDate(story.publishedAt)}
              </time>
            </p>
            <h1>{story.title}</h1>
            <div className="detail-meta-bar">
              <div className="detail-person">
                <PlayerHead uuid={story.author.minecraftId} />
                <div>
                  <span>Written by</span>
                  <strong>{story.author.username}</strong>
                </div>
              </div>
              {story.canManage ? (
                <Link
                  className="secondary-button"
                  to={`/stories/${encodeURIComponent(story.slug)}/edit`}
                >
                  Edit story
                </Link>
              ) : null}
            </div>
          </header>

          {story.excerpt ? (
            <p className="detail-excerpt">{story.excerpt}</p>
          ) : null}

          <div className="detail-body">
            {splitParagraphs(story.body).map((paragraph, index) => (
              <p key={index}>{paragraph}</p>
            ))}
          </div>
        </article>
      )}
    </DetailShell>
  )
}
