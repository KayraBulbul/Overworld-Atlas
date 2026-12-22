import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { describeError } from '../../api/client'
import { formatStoryDate, utcIsoToMelbourneInput } from '../../api/dateTime'
import { ConfirmDialog } from '../../components/content/ConfirmDialog'
import { FormError } from '../../components/forms/FormFeedback'
import { AccessDialog } from '../access/AccessDialog'
import { PlayerHead } from '../server-status/PlayerHead'
import { ScreenshotMetadataFields } from './ScreenshotMetadataFields'
import {
  buildScreenshotMapLink,
  dimensionLabels,
  emptyScreenshotMetadata,
  formatScreenshotCoords,
  parseScreenshotMetadataForm,
  type ScreenshotItem,
} from './screenshotsApi'
import { useDeleteScreenshot, useUpdateScreenshot } from './useScreenshots'

type ScreenshotLightboxProps = {
  screenshot: ScreenshotItem | null
  open: boolean
  isLoading: boolean
  errorMessage: string | null
  onPrevious?: () => void
  onNext?: () => void
  onClose: () => void
}

export function ScreenshotLightbox({
  screenshot,
  open,
  isLoading,
  errorMessage,
  onPrevious,
  onNext,
  onClose,
}: ScreenshotLightboxProps) {
  const updateMutation = useUpdateScreenshot()
  const deleteMutation = useDeleteScreenshot()

  const [isEditing, setIsEditing] = useState(false)
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [initialTakenDate, setInitialTakenDate] = useState('')
  const [metadata, setMetadata] = useState(emptyScreenshotMetadata)

  useEffect(() => {
    setIsEditing(false)
    setConfirmDeleteOpen(false)
    setFormError(null)
  }, [screenshot?.id, open])

  useEffect(() => {
    if (!open || isEditing || confirmDeleteOpen) {
      return
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === 'ArrowLeft' && onPrevious) {
        event.preventDefault()
        onPrevious()
      } else if (event.key === 'ArrowRight' && onNext) {
        event.preventDefault()
        onNext()
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [open, isEditing, confirmDeleteOpen, onPrevious, onNext])

  function beginEditing() {
    if (!screenshot) {
      return
    }
    const { title, caption, dimension, coordinates } = screenshot
    const takenDate = utcIsoToMelbourneInput(screenshot.takenAt).slice(0, 10)
    setInitialTakenDate(takenDate)
    setMetadata({
      title,
      caption,
      takenDate,
      dimension: dimension ?? '',
      coordX: String(coordinates?.x ?? ''),
      coordY: String(coordinates?.y ?? ''),
      coordZ: String(coordinates?.z ?? ''),
    })
    setFormError(null)
    setIsEditing(true)
  }

  async function handleSaveEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!screenshot) {
      return
    }
    setFormError(null)
    const { takenDate } = metadata
    const parsed = parseScreenshotMetadataForm({
      ...metadata,
      takenDate: takenDate !== initialTakenDate ? takenDate : '',
    })
    if (!parsed.payload) {
      setFormError(parsed.error)
      return
    }
    try {
      await updateMutation.mutateAsync({
        id: screenshot.id,
        payload: parsed.payload,
      })
      setIsEditing(false)
    } catch (error) {
      setFormError(
        describeError(error, 'Unable to save screenshot details right now.'),
      )
    }
  }

  async function handleConfirmDelete() {
    if (!screenshot) {
      return
    }
    setFormError(null)
    try {
      await deleteMutation.mutateAsync(screenshot.id)
      setConfirmDeleteOpen(false)
      onClose()
    } catch (error) {
      setConfirmDeleteOpen(false)
      setFormError(
        describeError(error, 'Unable to delete this screenshot right now.'),
      )
    }
  }

  const mapLink = screenshot ? buildScreenshotMapLink(screenshot) : null

  return (
    <>
      <AccessDialog
        open={open}
        onClose={() => {
          if (!updateMutation.isPending && !deleteMutation.isPending) {
            onClose()
          }
        }}
        className="screenshot-lightbox-dialog"
        closeLabel="Close screenshot viewer"
        titleId="screenshot-lightbox-title"
      >
        {isLoading ? (
          <div className="lightbox-state">
            <h2 id="screenshot-lightbox-title">Loading screenshot</h2>
            <p className="account-subtext">
              Retrieving full-resolution image from the gallery...
            </p>
          </div>
        ) : errorMessage || !screenshot ? (
          <div className="lightbox-state">
            <h2 id="screenshot-lightbox-title">Screenshot unavailable</h2>
            <p className="account-subtext">
              {errorMessage ?? 'This screenshot could not be found.'}
            </p>
          </div>
        ) : (
          <div className="lightbox-layout">
            <div className="lightbox-media-pane">
              <img
                className="lightbox-image"
                src={screenshot.imageUrl}
                width={screenshot.width}
                height={screenshot.height}
                alt={screenshot.title}
              />
              {onPrevious || onNext ? (
                <div className="lightbox-nav-controls">
                  <button
                    className="secondary-button"
                    type="button"
                    disabled={!onPrevious}
                    onClick={onPrevious}
                    aria-label="Previous screenshot"
                  >
                    &lt;- Previous
                  </button>
                  <button
                    className="secondary-button"
                    type="button"
                    disabled={!onNext}
                    onClick={onNext}
                    aria-label="Next screenshot"
                  >
                    Next -&gt;
                  </button>
                </div>
              ) : null}
            </div>

            <div className="lightbox-details-pane">
              {isEditing ? (
                <form
                  className="editor-form"
                  onSubmit={(e) => void handleSaveEdit(e)}
                  noValidate
                >
                  <p className="eyebrow">Edit screenshot</p>
                  <h2 id="screenshot-lightbox-title">Update details</h2>

                  <ScreenshotMetadataFields
                    values={metadata}
                    onChange={setMetadata}
                  />

                  <FormError message={formError} />

                  <div className="confirm-dialog-actions">
                    <button
                      className="secondary-button"
                      type="button"
                      disabled={updateMutation.isPending}
                      onClick={() => setIsEditing(false)}
                    >
                      Cancel
                    </button>
                    <button
                      className="primary-button"
                      type="submit"
                      disabled={updateMutation.isPending}
                    >
                      {updateMutation.isPending ? 'Saving...' : 'Save changes'}
                    </button>
                  </div>
                </form>
              ) : (
                <>
                  <p className="eyebrow">
                    Captured{' '}
                    <time dateTime={screenshot.takenAt}>
                      {formatStoryDate(screenshot.takenAt)}
                    </time>
                  </p>
                  <h2 id="screenshot-lightbox-title">{screenshot.title}</h2>

                  <FormError message={formError} />

                  <div className="detail-person">
                    <PlayerHead uuid={screenshot.uploader.minecraftId} />
                    <div>
                      <span>Captured by</span>
                      <strong>{screenshot.uploader.username}</strong>
                    </div>
                  </div>

                  {screenshot.caption ? (
                    <p className="lightbox-caption">{screenshot.caption}</p>
                  ) : null}

                  {screenshot.dimension || screenshot.coordinates ? (
                    <div className="lightbox-location-card">
                      {screenshot.dimension ? (
                        <span
                          className="dimension-badge"
                          data-dimension={screenshot.dimension}
                        >
                          {dimensionLabels[screenshot.dimension]}
                        </span>
                      ) : null}
                      {screenshot.coordinates ? (
                        <span className="lightbox-coords">
                          {formatScreenshotCoords(screenshot.coordinates)}
                        </span>
                      ) : null}
                      {mapLink ? (
                        <Link
                          className="section-link"
                          to={mapLink}
                          onClick={onClose}
                        >
                          View on map <span aria-hidden="true">-&gt;</span>
                        </Link>
                      ) : null}
                    </div>
                  ) : null}

                  <div className="lightbox-actions">
                    <a
                      className="secondary-button"
                      href={screenshot.imageUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Open original
                    </a>
                    {screenshot.canManage ? (
                      <>
                        <button
                          className="secondary-button"
                          type="button"
                          onClick={beginEditing}
                        >
                          Edit details
                        </button>
                        <button
                          className="danger-button"
                          type="button"
                          onClick={() => setConfirmDeleteOpen(true)}
                        >
                          Delete
                        </button>
                      </>
                    ) : null}
                  </div>
                </>
              )}
            </div>
          </div>
        )}
      </AccessDialog>

      <ConfirmDialog
        open={confirmDeleteOpen}
        title="Delete this screenshot?"
        description={
          screenshot
            ? `Permanently delete "${screenshot.title}" from the gallery? This cannot be undone.`
            : ''
        }
        confirmLabel="Delete permanently"
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleConfirmDelete()}
        onClose={() => setConfirmDeleteOpen(false)}
      />
    </>
  )
}
