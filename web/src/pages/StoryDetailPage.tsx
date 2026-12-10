import { useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { formatStoryDate } from '../api/dateTime'
import { DetailShell, splitParagraphs } from '../components/content/DetailShell'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { useStory, useUpdateStory } from '../features/stories/useStories'

export function StoryDetailPage() {
  const { slug = '' } = useParams()
  const storyQuery = useStory(slug)
  const publishMutation = useUpdateStory(slug)
  const [publishingSlug, setPublishingSlug] = useState<string | null>(null)
  const [publishError, setPublishError] = useState<{
    slug: string
    message: string
  } | null>(null)

  const isPublishingCurrent = publishingSlug === slug
  const activePublishError =
    publishError?.slug === slug ? publishError.message : null

  async function handlePublish() {
    setPublishError(null)
    setPublishingSlug(slug)
    try {
      // Refetch before full-object PATCH so concurrent edits in another tab aren't overwritten.
      // Abort if the refresh fails instead of falling back to stale cached data.
      const refreshed = await storyQuery.refetch({ throwOnError: true })
      if (refreshed.isError || !refreshed.data) {
        throw (
          refreshed.error ??
          new Error('Unable to verify the latest draft before publishing.')
        )
      }
      const latest = refreshed.data
      if (latest.isPublished) {
        return
      }
      await publishMutation.mutateAsync({
        title: latest.title,
        excerpt: latest.excerptIsAuto ? undefined : latest.excerpt || undefined,
        body: latest.body,
        isPublished: true,
      })
    } catch (error) {
      setPublishError({
        slug,
        message:
          error instanceof ApiError
            ? error.message
            : 'Unable to publish this story right now.',
      })
    } finally {
      setPublishingSlug((current) => (current === slug ? null : current))
    }
  }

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
                <div className="detail-meta-actions">
                  {story.isPublished === false ? (
                    <button
                      className="primary-button"
                      type="button"
                      disabled={isPublishingCurrent}
                      onClick={() => void handlePublish()}
                    >
                      {isPublishingCurrent ? 'Publishing...' : 'Publish story'}
                    </button>
                  ) : null}
                  <Link
                    className="secondary-button"
                    to={`/stories/${encodeURIComponent(story.slug)}/edit`}
                  >
                    Edit story
                  </Link>
                </div>
              ) : null}
            </div>
          </header>

          {activePublishError ? (
            <p className="form-error" role="alert">
              {activePublishError}
            </p>
          ) : null}

          {story.coverImage ? (
            <figure className="story-detail-cover">
              <img
                className="story-detail-cover-img"
                src={story.coverImage.url}
                width={story.coverImage.width}
                height={story.coverImage.height}
                decoding="async"
                alt=""
              />
            </figure>
          ) : null}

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
