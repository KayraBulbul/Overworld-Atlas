import { Link, useSearchParams } from 'react-router-dom'
import { formatStoryDate } from '../api/dateTime'
import { ArchiveEmpty } from '../components/content/ArchiveEmpty'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { PaginationNav } from '../components/content/PaginationNav'
import { ToggleButton } from '../components/forms/ToggleButton'
import { useAuth } from '../features/auth/authContext'
import { useAccountStories } from '../features/auth/useAuth'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { StoryLink } from '../features/stories/StoryLink'
import { useStories } from '../features/stories/useStories'
import { parsePageParam } from '../api/pageParam'

const storiesPageSize = 12

export function StoriesPage() {
  const { user, isLoading: authLoading } = useAuth()
  const canAuthor = Boolean(user?.canAuthor)
  const [searchParams, setSearchParams] = useSearchParams()
  const page = parsePageParam(searchParams.get('page'))
  const wantsDrafts = searchParams.get('view') === 'drafts'
  const resolvingDraftsAuth = wantsDrafts && authLoading
  const showingDrafts = canAuthor && wantsDrafts
  const storiesQuery = useStories(
    { page, pageSize: storiesPageSize },
    { enabled: !showingDrafts && !resolvingDraftsAuth },
  )
  const accountStoriesQuery = useAccountStories(canAuthor)

  const stories = storiesQuery.data?.stories ?? []
  const drafts = (accountStoriesQuery.data?.stories ?? []).filter(
    (story) => !story.isPublished,
  )
  const displayedPage = storiesQuery.data?.page ?? page
  const pageOffset = (displayedPage - 1) * storiesPageSize
  const isOutOfRangePage = stories.length === 0 && page > 1

  function handlePageChange(nextPage: number) {
    const next = new URLSearchParams()
    if (nextPage > 1) {
      next.set('page', String(nextPage))
    }
    setSearchParams(next, { preventScrollReset: true })
  }

  function handleViewChange(view: 'published' | 'drafts') {
    const next = new URLSearchParams()
    if (view === 'drafts') {
      next.set('view', 'drafts')
    }
    setSearchParams(next, { preventScrollReset: true })
  }

  return (
    <>
      <PageMasthead
        title="Stories from the world"
        description="Build journals, travel logs, and records of the moments worth remembering."
      />
      <section className="page-shell page-content" aria-label="Story archive">
        {canAuthor ? (
          <div className="archive-action-bar archive-action-bar-split">
            <div
              className="archive-view-toggle"
              role="group"
              aria-label="Story archive filter"
            >
              <ToggleButton
                pressed={!showingDrafts}
                onClick={() => handleViewChange('published')}
              >
                Published
              </ToggleButton>
              <ToggleButton
                pressed={showingDrafts}
                onClick={() => handleViewChange('drafts')}
              >
                {drafts.length > 0
                  ? `My drafts (${drafts.length})`
                  : 'My drafts'}
              </ToggleButton>
            </div>
            <Link className="primary-button" to="/stories/new">
              Write a story
            </Link>
          </div>
        ) : null}
        {resolvingDraftsAuth ? (
          <ContentState
            kind="loading"
            title="Loading your drafts"
            message="Checking your member session."
          />
        ) : showingDrafts ? (
          accountStoriesQuery.isPending ? (
            <ContentState
              kind="loading"
              title="Loading your drafts"
              message="Fetching your unpublished stories."
            />
          ) : accountStoriesQuery.isError && !accountStoriesQuery.data ? (
            <ContentState
              kind="error"
              title="Unable to load drafts"
              message="We could not retrieve your drafts right now. Please try again."
              actionLabel="Try again"
              onAction={() => void accountStoriesQuery.refetch()}
            />
          ) : drafts.length === 0 ? (
            <ArchiveEmpty
              eyebrow="Drafts"
              title="No drafts yet"
              message="Stories you save as drafts will appear here until you publish them to the archive."
            />
          ) : (
            <div className="account-card">
              <div className="account-content-list story-drafts-list">
                {drafts.map((draft) => (
                  <article
                    className="account-content-row"
                    data-testid="story-draft-entry"
                    key={draft.slug}
                  >
                    <div>
                      <div className="account-row-badges">
                        <span className="publish-badge" data-published={false}>
                          Draft
                        </span>
                        <span className="account-row-date">
                          {draft.updatedAt
                            ? `Updated ${formatStoryDate(draft.updatedAt)}`
                            : 'Not published yet'}
                        </span>
                      </div>
                      <h2>
                        <StoryLink
                          className="editorial-heading-link"
                          slug={draft.slug}
                        >
                          {draft.title}
                        </StoryLink>
                      </h2>
                      <p className="account-subtext">{draft.excerpt}</p>
                    </div>
                    <div className="account-row-actions">
                      <StoryLink
                        className="secondary-button"
                        slug={draft.slug}
                        aria-label={`View ${draft.title}`}
                      >
                        View
                      </StoryLink>
                      <Link
                        className="secondary-button"
                        to={`/stories/${encodeURIComponent(draft.slug)}/edit`}
                        aria-label={`Edit ${draft.title}`}
                      >
                        Edit
                      </Link>
                    </div>
                  </article>
                ))}
              </div>
            </div>
          )
        ) : storiesQuery.isPending ? (
          <ContentState
            kind="loading"
            title="Loading story archive"
            message="Fetching published stories from the Overworld Atlas archive."
          />
        ) : storiesQuery.isError && !storiesQuery.data ? (
          <ContentState
            kind="error"
            title="Unable to load stories"
            message="We could not retrieve the story archive right now. Please try again."
            actionLabel="Try again"
            onAction={() => void storiesQuery.refetch()}
          />
        ) : isOutOfRangePage ? (
          <ArchiveEmpty
            eyebrow="Archive status"
            title={`Page ${page} is out of range`}
            message="There are no published stories on this page. Return to the first page of the archive."
            actionLabel="Return to page 1"
            onAction={() => handlePageChange(1)}
          />
        ) : stories.length === 0 ? (
          <ArchiveEmpty
            eyebrow="Archive status"
            title="No stories published yet"
            message="Field notes, expedition logs, and build journals will appear here once community members publish them."
          />
        ) : (
          <>
            <div className="story-archive">
              {stories.map((story, index) => {
                const entryNumber = pageOffset + index + 1

                return (
                  <article
                    className="story-archive-entry"
                    data-has-cover={Boolean(story.coverImage)}
                    data-testid="story-archive-entry"
                    key={story.slug}
                  >
                    <span className="story-archive-number" aria-hidden="true">
                      {String(entryNumber).padStart(2, '0')}
                    </span>
                    <div className="story-archive-body">
                      <p className="story-meta">
                        Field note /{' '}
                        <time dateTime={story.publishedAt ?? undefined}>
                          {formatStoryDate(story.publishedAt)}
                        </time>
                      </p>
                      <h2>
                        <StoryLink
                          className="editorial-heading-link"
                          slug={story.slug}
                        >
                          {story.title}
                        </StoryLink>
                      </h2>
                      <p className="story-archive-excerpt">{story.excerpt}</p>
                      <StoryLink className="read-more-link" slug={story.slug}>
                        Read story <span aria-hidden="true">-&gt;</span>
                      </StoryLink>
                    </div>
                    {story.coverImage ? (
                      <StoryLink
                        className="story-archive-cover"
                        slug={story.slug}
                        tabIndex={-1}
                        aria-hidden="true"
                        onFocus={undefined}
                      >
                        <img
                          src={story.coverImage.thumbUrl}
                          width={story.coverImage.width}
                          height={story.coverImage.height}
                          loading="lazy"
                          decoding="async"
                          alt=""
                        />
                      </StoryLink>
                    ) : null}
                    <div className="story-archive-author">
                      <PlayerHead
                        uuid={story.author.minecraftId}
                        className="story-author-head"
                      />
                      <div>
                        <span>Written by</span>
                        <strong>{story.author.username}</strong>
                      </div>
                    </div>
                  </article>
                )
              })}
            </div>

            <PaginationNav
              meta={storiesQuery.data}
              onPageChange={handlePageChange}
              label="Story archive pagination"
            />
          </>
        )}
      </section>
    </>
  )
}
