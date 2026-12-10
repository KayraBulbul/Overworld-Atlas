import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { formatStoryDate } from '../api/dateTime'
import { parsePageParam } from '../api/pageParam'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { PaginationNav } from '../components/content/PaginationNav'
import { useAuth } from '../features/auth/authContext'
import { ScreenshotLightbox } from '../features/screenshots/ScreenshotLightbox'
import {
  dimensionLabels,
  formatScreenshotCoords,
  isScreenshotDimension,
  type ScreenshotDimension,
} from '../features/screenshots/screenshotsApi'
import { UploadScreenshotDialog } from '../features/screenshots/UploadScreenshotDialog'
import {
  useScreenshot,
  useScreenshots,
} from '../features/screenshots/useScreenshots'
import { PlayerHead } from '../features/server-status/PlayerHead'

const screenshotsPageSize = 12

const dimensionFilters: Array<{
  value: ScreenshotDimension | ''
  label: string
}> = [
  { value: '', label: 'All realms' },
  { value: 'overworld', label: 'Overworld' },
  { value: 'nether', label: 'Nether' },
  { value: 'end', label: 'The End' },
]

export function ScreenshotsPage() {
  const { user } = useAuth()
  const canAuthor = Boolean(user?.canAuthor)
  const [searchParams, setSearchParams] = useSearchParams()
  const page = parsePageParam(searchParams.get('page'))
  const rawDimension = searchParams.get('dimension')
  const dimension: ScreenshotDimension | '' = isScreenshotDimension(
    rawDimension,
  )
    ? rawDimension
    : ''
  const viewId = searchParams.get('view')?.trim() ?? ''
  const wantsUpload = searchParams.get('upload') === '1'

  const [uploadOpen, setUploadOpen] = useState(false)

  useEffect(() => {
    if (wantsUpload && canAuthor) {
      setUploadOpen(true)
      const next = new URLSearchParams(searchParams)
      next.delete('upload')
      setSearchParams(next, { replace: true })
    }
  }, [wantsUpload, canAuthor, searchParams, setSearchParams])

  const screenshotsQuery = useScreenshots({
    page,
    pageSize: screenshotsPageSize,
    dimension,
  })
  const screenshots = screenshotsQuery.data?.screenshots ?? []
  const displayedPage = screenshotsQuery.data?.page ?? page
  const pageOffset = (displayedPage - 1) * screenshotsPageSize
  const isOutOfRangePage = screenshots.length === 0 && page > 1

  const activeIndex = viewId
    ? screenshots.findIndex((item) => item.id === viewId)
    : -1
  const fromList = activeIndex >= 0 ? screenshots[activeIndex] : null

  const fallbackDetailQuery = useScreenshot(viewId, {
    enabled: viewId.length > 0 && !fromList,
  })
  const activeScreenshot = fromList ?? fallbackDetailQuery.data ?? null

  function updateSearch(
    mutate: (next: URLSearchParams) => void,
    options: { replace?: boolean } = {},
  ) {
    const next = new URLSearchParams(searchParams)
    mutate(next)
    setSearchParams(next, {
      preventScrollReset: true,
      replace: options.replace,
    })
  }

  function handleDimensionChange(nextDimension: ScreenshotDimension | '') {
    updateSearch((next) => {
      if (nextDimension) {
        next.set('dimension', nextDimension)
      } else {
        next.delete('dimension')
      }
      next.delete('page')
    })
  }

  function handlePageChange(nextPage: number) {
    updateSearch((next) => {
      if (nextPage > 1) {
        next.set('page', String(nextPage))
      } else {
        next.delete('page')
      }
    })
  }

  function openLightbox(id: string, replace = false) {
    updateSearch(
      (next) => {
        next.set('view', id)
      },
      { replace },
    )
  }

  function closeLightbox() {
    updateSearch((next) => {
      next.delete('view')
    })
  }

  const hasPrevious = activeIndex > 0
  const hasNext = activeIndex >= 0 && activeIndex < screenshots.length - 1

  return (
    <>
      <PageMasthead
        title="Screenshots from the world"
        description="A community gallery of builds, expeditions, and ordinary evenings around GoonSquadSMP."
      />

      <section
        className="page-shell page-content"
        aria-label="Screenshot gallery"
      >
        <div className="archive-action-bar archive-action-bar-split">
          <div
            className="archive-view-toggle"
            role="group"
            aria-label="Filter screenshots by dimension"
          >
            {dimensionFilters.map((option) => (
              <button
                key={option.value || 'all'}
                className="secondary-button"
                type="button"
                aria-pressed={dimension === option.value}
                data-active={dimension === option.value}
                onClick={() => handleDimensionChange(option.value)}
              >
                {option.label}
              </button>
            ))}
          </div>

          {canAuthor ? (
            <button
              className="primary-button"
              type="button"
              onClick={() => setUploadOpen(true)}
            >
              Upload screenshot
            </button>
          ) : null}
        </div>

        {screenshotsQuery.isPending ? (
          <ContentState
            kind="loading"
            title="Loading gallery"
            message="Fetching screenshots from the archive..."
          />
        ) : screenshotsQuery.isError && !screenshotsQuery.data ? (
          <ContentState
            kind="error"
            title="Gallery unavailable"
            message="We could not load screenshots right now. Please try again."
            actionLabel="Try again"
            onAction={() => void screenshotsQuery.refetch()}
          />
        ) : isOutOfRangePage ? (
          <div className="archive-empty" role="status">
            <p className="eyebrow">Gallery status</p>
            <strong>Page {page} is out of range</strong>
            <p>
              There are no screenshots on this page. Return to the first page of
              the gallery.
            </p>
            <button
              className="content-state-action"
              type="button"
              onClick={() => handlePageChange(1)}
            >
              Return to page 1
            </button>
          </div>
        ) : screenshots.length === 0 ? (
          <div className="archive-empty" role="status">
            <p className="eyebrow">Gallery status</p>
            <strong>
              {dimension
                ? `No ${dimensionLabels[dimension]} screenshots yet`
                : 'No screenshots yet'}
            </strong>
            <p>
              {dimension
                ? 'Try switching to All realms or upload the first capture from this dimension.'
                : 'No screenshots have been shared yet.'}
            </p>
            {dimension ? (
              <button
                className="content-state-action"
                type="button"
                onClick={() => handleDimensionChange('')}
              >
                Show all realms
              </button>
            ) : canAuthor ? (
              <button
                className="primary-button"
                type="button"
                onClick={() => setUploadOpen(true)}
              >
                Upload first screenshot
              </button>
            ) : null}
          </div>
        ) : (
          <>
            <div
              className="screenshot-gallery"
              aria-busy={screenshotsQuery.isFetching ? true : undefined}
            >
              {screenshots.map((screenshot, index) => (
                <article
                  className="screenshot-gallery-entry"
                  data-featured={index === 0 || index === 3}
                  data-testid="screenshot-entry"
                  key={screenshot.id}
                >
                  <button
                    className="screenshot-card-trigger"
                    type="button"
                    onClick={() => openLightbox(screenshot.id)}
                    aria-label={`View screenshot: ${screenshot.title}`}
                  >
                    <div className="screenshot-media-frame">
                      <img
                        className="screenshot-media-img"
                        src={screenshot.thumbUrl}
                        width={screenshot.width}
                        height={screenshot.height}
                        loading={index < 2 ? 'eager' : 'lazy'}
                        decoding="async"
                        alt={screenshot.title}
                      />
                    </div>
                  </button>
                  <div className="screenshot-entry-meta">
                    <span className="screenshot-entry-index">
                      {String(pageOffset + index + 1).padStart(2, '0')}
                    </span>
                    <h2>
                      <button
                        className="editorial-heading-link screenshot-title-button"
                        type="button"
                        onClick={() => openLightbox(screenshot.id)}
                      >
                        {screenshot.title}
                      </button>
                    </h2>
                    <p className="screenshot-entry-byline">
                      <PlayerHead
                        uuid={screenshot.uploader.minecraftId}
                        className="screenshot-uploader-head"
                      />
                      <span>
                        Captured by {screenshot.uploader.username} /{' '}
                        <time dateTime={screenshot.takenAt}>
                          {formatStoryDate(screenshot.takenAt)}
                        </time>
                      </span>
                    </p>
                    {screenshot.dimension || screenshot.coordinates ? (
                      <p className="screenshot-entry-location">
                        {screenshot.dimension ? (
                          <span
                            className="dimension-badge"
                            data-dimension={screenshot.dimension}
                          >
                            {dimensionLabels[screenshot.dimension]}
                          </span>
                        ) : null}
                        {screenshot.coordinates ? (
                          <span>
                            {formatScreenshotCoords(screenshot.coordinates)}
                          </span>
                        ) : null}
                      </p>
                    ) : null}
                  </div>
                </article>
              ))}
            </div>

            {screenshotsQuery.data ? (
              <PaginationNav
                meta={screenshotsQuery.data}
                label="Screenshot gallery pages"
                onPageChange={handlePageChange}
              />
            ) : null}
          </>
        )}
      </section>

      <UploadScreenshotDialog
        open={uploadOpen}
        onClose={() => setUploadOpen(false)}
        onUploaded={(created) => {
          updateSearch((next) => {
            next.delete('page')
            if (dimension && created.dimension !== dimension) {
              next.delete('dimension')
            }
          })
        }}
      />

      <ScreenshotLightbox
        open={viewId.length > 0}
        screenshot={activeScreenshot}
        isLoading={
          viewId.length > 0 && !fromList && fallbackDetailQuery.isPending
        }
        errorMessage={
          viewId.length > 0 && !fromList && fallbackDetailQuery.isError
            ? 'This screenshot does not exist or may have been deleted.'
            : null
        }
        hasPrevious={hasPrevious}
        hasNext={hasNext}
        onPrevious={
          hasPrevious
            ? () => openLightbox(screenshots[activeIndex - 1].id, true)
            : undefined
        }
        onNext={
          hasNext
            ? () => openLightbox(screenshots[activeIndex + 1].id, true)
            : undefined
        }
        onClose={closeLightbox}
      />
    </>
  )
}
