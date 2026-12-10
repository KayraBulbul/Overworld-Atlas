import { useEffect, useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { formatStoryDate } from '../../api/dateTime'
import { ConfirmDialog } from '../../components/content/ConfirmDialog'
import { AccessDialog } from '../access/AccessDialog'
import { PlayerHead } from '../server-status/PlayerHead'
import {
  buildScreenshotMapLink,
  dimensionLabels,
  formatScreenshotCoords,
  parseScreenshotMetadataForm,
  type ScreenshotDimension,
  type ScreenshotItem,
} from './screenshotsApi'
import { useDeleteScreenshot, useUpdateScreenshot } from './useScreenshots'

type ScreenshotLightboxProps = {
  screenshot: ScreenshotItem | null
  open: boolean
  isLoading?: boolean
  errorMessage?: string | null
  hasPrevious?: boolean
  hasNext?: boolean
  onPrevious?: () => void
  onNext?: () => void
  onClose: () => void
  onDeleted?: (id: string) => void
}

const melbourneDateInputFormatter = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Australia/Melbourne',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})

function isoToMelbourneDateInput(iso: string | null | undefined): string {
  if (!iso) {
    return ''
  }
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return melbourneDateInputFormatter.format(date)
}

export function ScreenshotLightbox({
  screenshot,
  open,
  isLoading = false,
  errorMessage = null,
  hasPrevious = false,
  hasNext = false,
  onPrevious,
  onNext,
  onClose,
  onDeleted,
}: ScreenshotLightboxProps) {
  const updateMutation = useUpdateScreenshot()
  const deleteMutation = useDeleteScreenshot()

  const [isEditing, setIsEditing] = useState(false)
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [title, setTitle] = useState('')
  const [caption, setCaption] = useState('')
  const [takenDate, setTakenDate] = useState('')
  const [initialTakenDate, setInitialTakenDate] = useState('')
  const [dimension, setDimension] = useState<ScreenshotDimension | ''>('')
  const [coordX, setCoordX] = useState('')
  const [coordY, setCoordY] = useState('')
  const [coordZ, setCoordZ] = useState('')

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
      if (event.key === 'ArrowLeft' && hasPrevious && onPrevious) {
        event.preventDefault()
        onPrevious()
      } else if (event.key === 'ArrowRight' && hasNext && onNext) {
        event.preventDefault()
        onNext()
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [
    open,
    isEditing,
    confirmDeleteOpen,
    hasPrevious,
    hasNext,
    onPrevious,
    onNext,
  ])

  function beginEditing() {
    if (!screenshot) {
      return
    }
    const initialDate = isoToMelbourneDateInput(screenshot.takenAt)
    setTitle(screenshot.title)
    setCaption(screenshot.caption)
    setTakenDate(initialDate)
    setInitialTakenDate(initialDate)
    setDimension(screenshot.dimension ?? '')
    setCoordX(screenshot.coordinates ? String(screenshot.coordinates.x) : '')
    setCoordY(
      typeof screenshot.coordinates?.y === 'number'
        ? String(screenshot.coordinates.y)
        : '',
    )
    setCoordZ(screenshot.coordinates ? String(screenshot.coordinates.z) : '')
    setFormError(null)
    setIsEditing(true)
  }

  async function handleSaveEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!screenshot) {
      return
    }
    setFormError(null)
    const parsed = parseScreenshotMetadataForm({
      title,
      caption,
      takenDate: takenDate !== initialTakenDate ? takenDate : '',
      dimension,
      coordX,
      coordY,
      coordZ,
    })
    if (parsed.error || !parsed.payload) {
      setFormError(parsed.error ?? 'Check your screenshot details.')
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
        error instanceof ApiError
          ? error.message
          : 'Unable to save screenshot details right now.',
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
      onDeleted?.(screenshot.id)
      onClose()
    } catch (error) {
      setConfirmDeleteOpen(false)
      setFormError(
        error instanceof ApiError
          ? error.message
          : 'Unable to delete this screenshot right now.',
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
              {hasPrevious || hasNext ? (
                <div className="lightbox-nav-controls">
                  <button
                    className="secondary-button"
                    type="button"
                    disabled={!hasPrevious}
                    onClick={onPrevious}
                    aria-label="Previous screenshot"
                  >
                    &lt;- Previous
                  </button>
                  <button
                    className="secondary-button"
                    type="button"
                    disabled={!hasNext}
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

                  {formError ? (
                    <p className="form-error" role="alert">
                      {formError}
                    </p>
                  ) : null}

                  <label className="editor-field">
                    <span>Title</span>
                    <input
                      type="text"
                      required
                      minLength={3}
                      maxLength={160}
                      value={title}
                      onChange={(e) => setTitle(e.target.value)}
                    />
                  </label>

                  <label className="editor-field">
                    <span>Caption (optional)</span>
                    <textarea
                      maxLength={1000}
                      rows={3}
                      value={caption}
                      onChange={(e) => setCaption(e.target.value)}
                    />
                  </label>

                  <div className="editor-field-grid">
                    <label className="editor-field">
                      <span>Date taken</span>
                      <input
                        type="date"
                        value={takenDate}
                        onChange={(e) => setTakenDate(e.target.value)}
                      />
                    </label>
                    <label className="editor-field">
                      <span>Dimension</span>
                      <select
                        value={dimension}
                        onChange={(e) =>
                          setDimension(
                            e.target.value as ScreenshotDimension | '',
                          )
                        }
                      >
                        <option value="">Not specified</option>
                        <option value="overworld">Overworld</option>
                        <option value="nether">Nether</option>
                        <option value="end">The End</option>
                      </select>
                    </label>
                  </div>

                  <div className="coord-field-grid">
                    <label className="editor-field">
                      <span>X</span>
                      <input
                        type="number"
                        step={1}
                        value={coordX}
                        onChange={(e) => setCoordX(e.target.value)}
                      />
                    </label>
                    <label className="editor-field">
                      <span>Y</span>
                      <input
                        type="number"
                        step={1}
                        value={coordY}
                        onChange={(e) => setCoordY(e.target.value)}
                      />
                    </label>
                    <label className="editor-field">
                      <span>Z</span>
                      <input
                        type="number"
                        step={1}
                        value={coordZ}
                        onChange={(e) => setCoordZ(e.target.value)}
                      />
                    </label>
                  </div>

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

                  {formError ? (
                    <p className="form-error" role="alert">
                      {formError}
                    </p>
                  ) : null}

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
