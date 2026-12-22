import { useState, type DragEvent, type FormEvent } from 'react'
import { FormError } from '../../components/forms/FormFeedback'
import { AccessDialog } from '../access/AccessDialog'
import { describeImageFile } from '../uploads/imageProcessing'
import type { UploadStage } from '../uploads/uploadsApi'
import { useImageUpload } from '../uploads/useImageUpload'
import { ScreenshotMetadataFields } from './ScreenshotMetadataFields'
import {
  emptyScreenshotMetadata,
  parseScreenshotMetadataForm,
  type ScreenshotItem,
} from './screenshotsApi'
import { useCreateScreenshot } from './useScreenshots'

type UploadScreenshotDialogProps = {
  open: boolean
  onClose: () => void
  onUploaded: (screenshot: ScreenshotItem) => void
}

const stageLabels: Record<UploadStage | 'publishing', string> = {
  optimizing: 'Optimizing image...',
  presigning: 'Preparing upload...',
  uploading: 'Uploading to storage...',
  publishing: 'Publishing...',
}

export function UploadScreenshotDialog({
  open,
  onClose,
  onUploaded,
}: UploadScreenshotDialogProps) {
  const createMutation = useCreateScreenshot()
  const image = useImageUpload('screenshot')
  const [isDragging, setIsDragging] = useState(false)
  const [metadata, setMetadata] = useState(emptyScreenshotMetadata)
  const [stage, setStage] = useState<UploadStage | 'publishing' | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const isBusy = stage !== null || createMutation.isPending

  function resetForm() {
    image.clear()
    setMetadata(emptyScreenshotMetadata)
    setStage(null)
    setErrorMessage(null)
  }

  function handleSafeClose() {
    if (!isBusy) {
      resetForm()
      onClose()
    }
  }

  function handleDrop(event: DragEvent<HTMLDivElement>) {
    event.preventDefault()
    setIsDragging(false)
    if (!isBusy) {
      setErrorMessage(image.selectFile(event.dataTransfer.files?.[0] ?? null))
    }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setErrorMessage(null)

    if (!image.file) {
      setErrorMessage('Select a PNG, JPEG, or WebP screenshot to upload.')
      return
    }

    const parsed = parseScreenshotMetadataForm(metadata)
    if (!parsed.payload) {
      setErrorMessage(parsed.error)
      return
    }

    try {
      const uploadId = await image.upload(image.file, setStage)
      setStage('publishing')
      const created = await createMutation.mutateAsync({
        uploadId,
        ...parsed.payload,
      })
      resetForm()
      onUploaded(created)
      onClose()
    } catch (error) {
      setStage(null)
      setErrorMessage(
        image.handleUploadError(
          error,
          'Unable to upload this screenshot right now.',
        ),
      )
    }
  }

  return (
    <AccessDialog
      open={open}
      onClose={handleSafeClose}
      className="upload-screenshot-dialog"
      closeLabel="Close upload screenshot dialog"
      titleId="upload-screenshot-title"
      descriptionId="upload-screenshot-description"
    >
      <p className="eyebrow">World gallery</p>
      <h2 id="upload-screenshot-title">Upload a screenshot</h2>
      <p className="dialog-description" id="upload-screenshot-description">
        Share a PNG, JPEG, or WebP capture up to 10 MB. Files over 5 MB are
        automatically optimized to WebP before upload.
      </p>

      <form
        className="editor-form"
        onSubmit={(e) => void handleSubmit(e)}
        noValidate
      >
        <div
          className="upload-dropzone"
          data-dragging={isDragging}
          data-has-file={Boolean(image.file)}
          onDragOver={(e) => {
            e.preventDefault()
            if (!isBusy) {
              setIsDragging(true)
            }
          }}
          onDragLeave={() => setIsDragging(false)}
          onDrop={handleDrop}
        >
          <input
            ref={image.inputRef}
            id="screenshot-file-input"
            className="visually-hidden"
            type="file"
            accept="image/png,image/jpeg,image/webp"
            disabled={isBusy}
            onChange={(e) =>
              setErrorMessage(image.selectFile(e.target.files?.[0] ?? null))
            }
          />
          {image.previewUrl && image.file ? (
            <div className="upload-preview-wrap">
              <img
                className="upload-preview-image"
                src={image.previewUrl}
                alt="Selected screenshot preview"
              />
              <div className="upload-preview-meta">
                <span>{describeImageFile(image.file)}</span>
                <button
                  className="secondary-button"
                  type="button"
                  disabled={isBusy}
                  onClick={() => image.inputRef.current?.click()}
                >
                  Change image
                </button>
              </div>
            </div>
          ) : (
            <label
              className="upload-dropzone-label"
              htmlFor="screenshot-file-input"
            >
              <strong>Choose an image or drop it here</strong>
              <span>PNG, JPEG, or WebP · max 10 MB</span>
            </label>
          )}
        </div>

        <ScreenshotMetadataFields
          isNew
          values={metadata}
          onChange={setMetadata}
          disabled={isBusy}
        />

        <FormError message={errorMessage} />

        <div className="confirm-dialog-actions">
          <button
            className="secondary-button"
            type="button"
            disabled={isBusy}
            onClick={handleSafeClose}
          >
            Cancel
          </button>
          <button className="primary-button" type="submit" disabled={isBusy}>
            {stage ? stageLabels[stage] : 'Publish screenshot'}
          </button>
        </div>
      </form>
    </AccessDialog>
  )
}
