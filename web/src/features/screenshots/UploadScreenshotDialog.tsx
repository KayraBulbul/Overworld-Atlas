import {
  useEffect,
  useRef,
  useState,
  type DragEvent,
  type FormEvent,
} from 'react'
import { ApiError } from '../../api/client'
import { AccessDialog } from '../access/AccessDialog'
import {
  AUTO_COMPRESS_THRESHOLD_BYTES,
  formatFileSize,
  validateSelectedImageFile,
} from '../uploads/imageProcessing'
import {
  isReusableUpload,
  uploadImageToR2,
  type UploadStage,
} from '../uploads/uploadsApi'
import {
  parseScreenshotMetadataForm,
  type ScreenshotDimension,
  type ScreenshotItem,
} from './screenshotsApi'
import { useCreateScreenshot } from './useScreenshots'

type UploadScreenshotDialogProps = {
  open: boolean
  onClose: () => void
  onUploaded?: (screenshot: ScreenshotItem) => void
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
  const fileInputRef = useRef<HTMLInputElement>(null)
  const cachedUploadRef = useRef<{
    file: File
    uploadId: string
    expiresAt: string
  } | null>(null)

  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const [isDragging, setIsDragging] = useState(false)
  const [title, setTitle] = useState('')
  const [caption, setCaption] = useState('')
  const [takenDate, setTakenDate] = useState('')
  const [dimension, setDimension] = useState<ScreenshotDimension | ''>('')
  const [coordX, setCoordX] = useState('')
  const [coordY, setCoordY] = useState('')
  const [coordZ, setCoordZ] = useState('')
  const [stage, setStage] = useState<UploadStage | 'publishing' | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const isBusy = stage !== null || createMutation.isPending

  useEffect(() => {
    if (!selectedFile) {
      setPreviewUrl(null)
      return
    }
    const url = URL.createObjectURL(selectedFile)
    setPreviewUrl(url)
    return () => URL.revokeObjectURL(url)
  }, [selectedFile])

  function resetForm() {
    cachedUploadRef.current = null
    setSelectedFile(null)
    setTitle('')
    setCaption('')
    setTakenDate('')
    setDimension('')
    setCoordX('')
    setCoordY('')
    setCoordZ('')
    setStage(null)
    setErrorMessage(null)
    if (fileInputRef.current) {
      fileInputRef.current.value = ''
    }
  }

  function handleSafeClose() {
    if (isBusy) {
      return
    }
    resetForm()
    onClose()
  }

  function acceptFile(file: File | null) {
    setErrorMessage(null)
    if (!file) {
      return
    }
    const err = validateSelectedImageFile(file)
    if (err) {
      setErrorMessage(err)
      return
    }
    cachedUploadRef.current = null
    setSelectedFile(file)
  }

  function handleDrop(event: DragEvent<HTMLDivElement>) {
    event.preventDefault()
    setIsDragging(false)
    if (isBusy) {
      return
    }
    const dropped = event.dataTransfer.files?.[0] ?? null
    acceptFile(dropped)
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setErrorMessage(null)

    if (!selectedFile) {
      setErrorMessage('Select a PNG, JPEG, or WebP screenshot to upload.')
      return
    }

    const parsed = parseScreenshotMetadataForm({
      title,
      caption,
      takenDate,
      dimension,
      coordX,
      coordY,
      coordZ,
    })
    if (parsed.error || !parsed.payload) {
      setErrorMessage(parsed.error ?? 'Check your screenshot details.')
      return
    }

    try {
      let uploadId: string
      if (isReusableUpload(cachedUploadRef.current, selectedFile)) {
        uploadId = cachedUploadRef.current!.uploadId
      } else {
        const uploaded = await uploadImageToR2(
          'screenshot',
          selectedFile,
          (nextStage) => setStage(nextStage),
        )
        uploadId = uploaded.uploadId
        cachedUploadRef.current = {
          file: selectedFile,
          uploadId: uploaded.uploadId,
          expiresAt: uploaded.expiresAt,
        }
      }
      setStage('publishing')
      const created = await createMutation.mutateAsync({
        uploadId,
        ...parsed.payload,
      })
      resetForm()
      onUploaded?.(created)
      onClose()
    } catch (error) {
      setStage(null)
      if (
        error instanceof ApiError &&
        (error.code === 'invalid_upload' ||
          error.code === 'upload_expired' ||
          error.code === 'upload_already_used' ||
          error.code === 'upload_not_found' ||
          error.code === 'invalid_image_content')
      ) {
        cachedUploadRef.current = null
      }
      setErrorMessage(
        error instanceof ApiError
          ? error.message
          : error instanceof Error
            ? error.message
            : 'Unable to upload this screenshot right now.',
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
          data-has-file={Boolean(selectedFile)}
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
            ref={fileInputRef}
            id="screenshot-file-input"
            className="visually-hidden"
            type="file"
            accept="image/png,image/jpeg,image/webp"
            disabled={isBusy}
            onChange={(e) => acceptFile(e.target.files?.[0] ?? null)}
          />
          {previewUrl && selectedFile ? (
            <div className="upload-preview-wrap">
              <img
                className="upload-preview-image"
                src={previewUrl}
                alt="Selected screenshot preview"
              />
              <div className="upload-preview-meta">
                <span>
                  {selectedFile.name} · {formatFileSize(selectedFile.size)}
                  {selectedFile.size > AUTO_COMPRESS_THRESHOLD_BYTES
                    ? ' (will optimize to WebP)'
                    : ''}
                </span>
                <button
                  className="secondary-button"
                  type="button"
                  disabled={isBusy}
                  onClick={() => fileInputRef.current?.click()}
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

        <label className="editor-field">
          <span>Title</span>
          <input
            type="text"
            required
            minLength={3}
            maxLength={160}
            disabled={isBusy}
            placeholder="e.g. First light over Goon Mountain"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </label>

        <label className="editor-field">
          <span>Caption (optional)</span>
          <textarea
            maxLength={1000}
            rows={3}
            disabled={isBusy}
            placeholder="Add notes about the build, shaders, or players in the frame."
            value={caption}
            onChange={(e) => setCaption(e.target.value)}
          />
        </label>

        <div className="editor-field-grid">
          <label className="editor-field">
            <span>Date taken (optional)</span>
            <input
              type="date"
              disabled={isBusy}
              value={takenDate}
              onChange={(e) => setTakenDate(e.target.value)}
            />
          </label>
          <label className="editor-field">
            <span>Dimension (optional)</span>
            <select
              disabled={isBusy}
              value={dimension}
              onChange={(e) =>
                setDimension(e.target.value as ScreenshotDimension | '')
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
            <span>X (optional)</span>
            <input
              type="number"
              step={1}
              disabled={isBusy}
              placeholder="-1129"
              value={coordX}
              onChange={(e) => setCoordX(e.target.value)}
            />
          </label>
          <label className="editor-field">
            <span>Y (optional)</span>
            <input
              type="number"
              step={1}
              disabled={isBusy}
              placeholder="119"
              value={coordY}
              onChange={(e) => setCoordY(e.target.value)}
            />
          </label>
          <label className="editor-field">
            <span>Z (optional)</span>
            <input
              type="number"
              step={1}
              disabled={isBusy}
              placeholder="1030"
              value={coordZ}
              onChange={(e) => setCoordZ(e.target.value)}
            />
          </label>
        </div>

        {errorMessage ? (
          <p className="form-error" role="alert">
            {errorMessage}
          </p>
        ) : null}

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
