import { useQueryClient } from '@tanstack/react-query'
import { Link, useSearchParams } from 'react-router-dom'
import { formatStoryDate } from '../api/dateTime'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { PaginationNav } from '../components/content/PaginationNav'
import { prefetchStory, useStories } from '../features/stories/useStories'
import { tw } from '../styles/tailwindStyles'

const storiesPageSize = 12
const storyTones = ['river', 'forest', 'ember', 'stone'] as const

function parsePageParam(raw: string | null) {
  if (!raw) {
    return 1
  }
  const parsed = Number.parseInt(raw, 10)
  return Number.isInteger(parsed) && parsed >= 1 ? parsed : 1
}

export function StoriesPage() {
  const queryClient = useQueryClient()
  const [searchParams, setSearchParams] = useSearchParams()
  const page = parsePageParam(searchParams.get('page'))
  const storiesQuery = useStories({ page, pageSize: storiesPageSize })

  const stories = storiesQuery.data?.stories ?? []
  const displayedPage = storiesQuery.data?.page ?? page
  const pageOffset = (displayedPage - 1) * storiesPageSize
  const isOutOfRangePage = stories.length === 0 && page > 1

  function handlePageChange(nextPage: number) {
    const next = new URLSearchParams()
    if (nextPage > 1) {
      next.set('page', String(nextPage))
    }
    setSearchParams(next)
  }

  return (
    <>
      <PageMasthead
        index="03"
        eyebrow="Field notes"
        title="Stories from the world"
        description="Build journals, travel logs, and records of the moments worth remembering."
        note="Published entries are ordered newest first from the Overworld Atlas archive."
      />
      <section
        className={tw('page-shell page-content')}
        aria-label="Story archive"
      >
        {storiesQuery.isPending ? (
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
          <div className={tw('archive-empty')} role="status">
            <p className={tw('eyebrow')}>Archive status</p>
            <strong>Page {page} is out of range</strong>
            <p>
              There are no published stories on this page. Return to the first
              page of the archive.
            </p>
            <button
              className={tw('content-state-action')}
              type="button"
              onClick={() => handlePageChange(1)}
            >
              Return to page 1
            </button>
          </div>
        ) : stories.length === 0 ? (
          <div className={tw('archive-empty')} role="status">
            <p className={tw('eyebrow')}>Archive status</p>
            <strong>No stories published yet</strong>
            <p>
              Field notes, expedition logs, and build journals will appear here
              once community members publish them.
            </p>
          </div>
        ) : (
          <>
            <div className={tw('story-archive')}>
              {stories.map((story, index) => {
                const entryNumber = pageOffset + index + 1
                const tone = storyTones[(entryNumber - 1) % storyTones.length]

                return (
                  <article
                    className={tw('story-archive-entry')}
                    data-testid="story-archive-entry"
                    key={story.slug}
                  >
                    <div
                      className={tw('story-artwork story-artwork-large')}
                      data-tone={tone}
                      aria-hidden="true"
                    >
                      <span>{String(entryNumber).padStart(2, '0')}</span>
                    </div>
                    <div>
                      <p className={tw('story-meta')}>
                        By {story.author.username} /{' '}
                        {story.publishedAt ? (
                          <time dateTime={story.publishedAt}>
                            {formatStoryDate(story.publishedAt)}
                          </time>
                        ) : (
                          <span>{formatStoryDate(story.publishedAt)}</span>
                        )}
                      </p>
                      <h2>
                        <Link
                          className={tw('editorial-heading-link')}
                          to={`/stories/${encodeURIComponent(story.slug)}`}
                          onMouseEnter={() =>
                            prefetchStory(queryClient, story.slug)
                          }
                          onFocus={() => prefetchStory(queryClient, story.slug)}
                        >
                          {story.title}
                        </Link>
                      </h2>
                      <p>{story.excerpt}</p>
                      <Link
                        className={tw('read-more-link')}
                        to={`/stories/${encodeURIComponent(story.slug)}`}
                        onMouseEnter={() =>
                          prefetchStory(queryClient, story.slug)
                        }
                        onFocus={() => prefetchStory(queryClient, story.slug)}
                      >
                        Read story <span aria-hidden="true">-&gt;</span>
                      </Link>
                    </div>
                  </article>
                )
              })}
            </div>

            <PaginationNav
              page={storiesQuery.data.page}
              totalPages={storiesQuery.data.totalPages}
              hasPrevious={storiesQuery.data.hasPrevious}
              hasNext={storiesQuery.data.hasNext}
              onPageChange={handlePageChange}
              label="Story archive pagination"
            />
          </>
        )}
      </section>
    </>
  )
}
