import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { ConfirmDialog } from '../components/content/ConfirmDialog'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { discordLoginUrl } from '../features/auth/authApi'
import { useAuth } from '../features/auth/authContext'
import type { StoryDetail } from '../features/stories/storiesApi'
import {
  useCreateStory,
  useDeleteStory,
  useStory,
  useUpdateStory,
} from '../features/stories/useStories'
import {
  AUTO_COMPRESS_THRESHOLD_BYTES,
  formatFileSize,
  validateSelectedImageFile,
} from '../features/uploads/imageProcessing'
import {
  isReusableUpload,
  uploadImageToR2,
  type UploadStage,
} from '../features/uploads/uploadsApi'

export function StoryEditorPage() {
  const { slug = '' } = useParams()
  const isEditing = slug.length > 0
  const { user, isLoading: authLoading } = useAuth()
  const storyQuery = useStory(slug)

  return (
    <>
      <PageMasthead
        title={isEditing ? 'Revise story' : 'Write a story'}
        description="Record build journals, expedition notes, and server history in plain-text paragraphs."
      />

      <section className="page-shell page-content" aria-label="Story editor">
        {authLoading ? (
          <ContentState
            kind="loading"
            title="Checking permissions"
            message="Verifying your member session."
          />
        ) : !user ? (
          <div className="account-gate">
            <p className="eyebrow">Member sign-in required</p>
            <h2>Log in to write or edit stories</h2>
            <p>Sign in with your linked Discord account to publish entries.</p>
            <div className="account-gate-actions">
              <a
                className="discord-login-button"
                href={discordLoginUrl(
                  isEditing
                    ? `/stories/${encodeURIComponent(slug)}/edit`
                    : '/stories/new',
                )}
              >
                Log In with Discord
              </a>
              <Link className="secondary-button" to="/stories">
                Back to stories
              </Link>
            </div>
          </div>
        ) : !isEditing && !user.canAuthor ? (
          <div className="account-gate">
            <p className="eyebrow">Author profile required</p>
            <h2>Cannot publish stories yet</h2>
            <p>
              {user.role === 'applicant'
                ? 'Only whitelisted Members and Admins can publish stories.'
                : 'Link your Minecraft player profile on your Account page before writing a story.'}
            </p>
            <div className="account-gate-actions">
              <Link className="primary-button" to="/account">
                Go to Account
              </Link>
              <Link className="secondary-button" to="/stories">
                Back to stories
              </Link>
            </div>
          </div>
        ) : isEditing && storyQuery.isPending ? (
          <ContentState
            kind="loading"
            title="Loading story"
            message="Fetching the entry for editing."
          />
        ) : isEditing && (storyQuery.isError || !storyQuery.data) ? (
          <ContentState
            kind="error"
            title="Story not available"
            message="This story could not be loaded or does not exist."
            actionLabel="Back to stories"
            onAction={() => window.history.back()}
          />
        ) : isEditing && !storyQuery.data?.canManage ? (
          <div className="account-gate">
            <p className="eyebrow">Permission denied</p>
            <h2>You cannot edit this story</h2>
            <p>Only the story author or an admin can modify this entry.</p>
            <div className="account-gate-actions">
              <Link
                className="secondary-button"
                to={`/stories/${encodeURIComponent(slug)}`}
              >
                Return to story
              </Link>
            </div>
          </div>
        ) : (
          <StoryEditorForm
            key={isEditing ? storyQuery.data?.slug : 'new'}
            existing={isEditing ? storyQuery.data : undefined}
          />
        )}
      </section>
    </>
  )
}

function StoryEditorForm({ existing }: { existing?: StoryDetail }) {
  const navigate = useNavigate()
  const isEditing = Boolean(existing)
  const createMutation = useCreateStory()
  const updateMutation = useUpdateStory(existing?.slug ?? '')
  const deleteMutation = useDeleteStory()

  const [title, setTitle] = useState(existing?.title ?? '')
  const [excerpt, setExcerpt] = useState(
    existing?.excerptIsAuto ? '' : (existing?.excerpt ?? ''),
  )
  const [body, setBody] = useState(existing?.body ?? '')
  const [coverFile, setCoverFile] = useState<File | null>(null)
  const [coverPreviewUrl, setCoverPreviewUrl] = useState<string | null>(null)
  const [removeCover, setRemoveCover] = useState(false)
  const [uploadStage, setUploadStage] = useState<UploadStage | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)
  const coverInputRef = useRef<HTMLInputElement>(null)
  const cachedCoverUploadRef = useRef<{
    file: File
    uploadId: string
    expiresAt: string
  } | null>(null)

  useEffect(() => {
    if (!coverFile) {
      setCoverPreviewUrl(null)
      return
    }
    const url = URL.createObjectURL(coverFile)
    setCoverPreviewUrl(url)
    return () => URL.revokeObjectURL(url)
  }, [coverFile])

  const existingCover = !removeCover ? (existing?.coverImage ?? null) : null
  const activeCoverSrc = coverPreviewUrl ?? existingCover?.thumbUrl ?? null
  const isSaving =
    uploadStage !== null || createMutation.isPending || updateMutation.isPending

  function handleCoverSelect(file: File | null) {
    setErrorMessage(null)
    if (!file) {
      return
    }
    const err = validateSelectedImageFile(file)
    if (err) {
      setErrorMessage(err)
      return
    }
    cachedCoverUploadRef.current = null
    setCoverFile(file)
    setRemoveCover(false)
  }

  function handleCoverClear() {
    cachedCoverUploadRef.current = null
    setCoverFile(null)
    if (existing?.coverImage) {
      setRemoveCover(true)
    }
    if (coverInputRef.current) {
      coverInputRef.current.value = ''
    }
  }

  async function save(isPublished: boolean) {
    setErrorMessage(null)

    const trimmedTitle = title.trim()
    const trimmedBody = body.trim()
    if (trimmedTitle.length < 3) {
      setErrorMessage('Title must be at least 3 characters.')
      return
    }
    if (trimmedBody.length < 10) {
      setErrorMessage('Story body must be at least 10 characters.')
      return
    }

    try {
      let coverUploadId: string | undefined
      if (coverFile) {
        if (isReusableUpload(cachedCoverUploadRef.current, coverFile)) {
          coverUploadId = cachedCoverUploadRef.current!.uploadId
        } else {
          const uploaded = await uploadImageToR2(
            'story_cover',
            coverFile,
            (stage) => setUploadStage(stage),
          )
          coverUploadId = uploaded.uploadId
          cachedCoverUploadRef.current = {
            file: coverFile,
            uploadId: uploaded.uploadId,
            expiresAt: uploaded.expiresAt,
          }
        }
      }
      setUploadStage(null)

      const payload = {
        title: trimmedTitle,
        excerpt: excerpt.trim() || undefined,
        body: trimmedBody,
        isPublished,
        coverUploadId,
        removeCover: !coverUploadId && removeCover ? true : undefined,
      }

      const saved = isEditing
        ? await updateMutation.mutateAsync(payload)
        : await createMutation.mutateAsync(payload)
      cachedCoverUploadRef.current = null
      void navigate(`/stories/${encodeURIComponent(saved.slug)}`)
    } catch (error) {
      setUploadStage(null)
      if (
        error instanceof ApiError &&
        (error.code === 'invalid_upload' ||
          error.code === 'upload_expired' ||
          error.code === 'upload_already_used' ||
          error.code === 'upload_not_found' ||
          error.code === 'invalid_image_content')
      ) {
        cachedCoverUploadRef.current = null
      }
      setErrorMessage(
        error instanceof ApiError
          ? error.message
          : error instanceof Error
            ? error.message
            : 'Unable to save this story right now.',
      )
    }
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void save(existing?.isPublished ?? true)
  }

  async function handleDelete() {
    if (!existing) {
      return
    }
    setErrorMessage(null)
    try {
      await deleteMutation.mutateAsync(existing.slug)
      void navigate('/account')
    } catch (error) {
      setConfirmDeleteOpen(false)
      setErrorMessage(
        error instanceof ApiError
          ? error.message
          : 'Unable to delete this story right now.',
      )
    }
  }

  return (
    <>
      <form className="editor-card editor-form" onSubmit={handleSubmit}>
        {existing ? (
          <div className="editor-status-bar">
            <span
              className="publish-badge"
              data-published={Boolean(existing.isPublished)}
            >
              {existing.isPublished ? 'Published' : 'Draft'}
            </span>
            <span className="account-subtext">
              Slug: <code>/stories/{existing.slug}</code> (fixed)
            </span>
          </div>
        ) : null}

        {errorMessage ? (
          <p className="form-error" role="alert">
            {errorMessage}
          </p>
        ) : null}

        <label className="editor-field">
          <span>Title</span>
          <input
            type="text"
            required
            minLength={3}
            maxLength={160}
            placeholder="e.g. Crossing the Pale Sea at Dusk"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </label>

        <label className="editor-field">
          <span>Excerpt (optional)</span>
          <input
            type="text"
            maxLength={400}
            placeholder="Leave blank to auto-generate from the opening paragraph"
            value={excerpt}
            onChange={(e) => setExcerpt(e.target.value)}
          />
        </label>

        <div className="editor-field">
          <span>Cover image (optional)</span>
          <div className="story-cover-picker">
            <input
              ref={coverInputRef}
              id="story-cover-file-input"
              className="visually-hidden"
              type="file"
              accept="image/png,image/jpeg,image/webp"
              disabled={isSaving}
              onChange={(e) => handleCoverSelect(e.target.files?.[0] ?? null)}
            />
            {activeCoverSrc ? (
              <div className="story-cover-preview">
                <img
                  className="story-cover-preview-img"
                  src={activeCoverSrc}
                  alt="Story cover preview"
                />
                <div className="upload-preview-meta">
                  <span>
                    {coverFile
                      ? `${coverFile.name} · ${formatFileSize(coverFile.size)}${
                          coverFile.size > AUTO_COMPRESS_THRESHOLD_BYTES
                            ? ' (will optimize to WebP)'
                            : ''
                        }`
                      : 'Current story cover'}
                  </span>
                  <div className="story-cover-actions">
                    <button
                      className="secondary-button"
                      type="button"
                      disabled={isSaving}
                      onClick={() => coverInputRef.current?.click()}
                    >
                      Replace cover
                    </button>
                    <button
                      className="danger-button"
                      type="button"
                      disabled={isSaving}
                      onClick={handleCoverClear}
                    >
                      Remove cover
                    </button>
                  </div>
                </div>
              </div>
            ) : (
              <label
                className="upload-dropzone-label story-cover-empty-label"
                htmlFor="story-cover-file-input"
              >
                <strong>Add an optional cover image</strong>
                <span>PNG, JPEG, or WebP · max 10 MB</span>
              </label>
            )}
          </div>
        </div>

        <label className="editor-field">
          <span>Story body</span>
          <textarea
            required
            minLength={10}
            maxLength={40000}
            rows={14}
            placeholder="Write your field note here. Separate paragraphs with a blank line."
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        </label>

        <div className="editor-actions">
          {isEditing ? (
            <>
              <button
                className="primary-button"
                type="submit"
                disabled={isSaving}
              >
                {uploadStage
                  ? 'Uploading cover...'
                  : isSaving
                    ? 'Saving...'
                    : existing?.isPublished
                      ? 'Save published changes'
                      : 'Save draft'}
              </button>
              <button
                className="secondary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void save(!existing?.isPublished)}
              >
                {existing?.isPublished ? 'Unpublish to draft' : 'Publish story'}
              </button>
              <Link
                className="secondary-button"
                to={`/stories/${encodeURIComponent(existing?.slug ?? '')}`}
              >
                Cancel
              </Link>
              <button
                className="danger-button editor-delete-button"
                type="button"
                disabled={isSaving || deleteMutation.isPending}
                onClick={() => setConfirmDeleteOpen(true)}
              >
                Delete story
              </button>
            </>
          ) : (
            <>
              <button
                className="primary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void save(true)}
              >
                {uploadStage
                  ? 'Uploading cover...'
                  : isSaving
                    ? 'Publishing...'
                    : 'Publish story'}
              </button>
              <button
                className="secondary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void save(false)}
              >
                Save as draft
              </button>
              <Link className="secondary-button" to="/stories">
                Cancel
              </Link>
            </>
          )}
        </div>
      </form>

      <ConfirmDialog
        open={confirmDeleteOpen}
        title="Delete this story?"
        description={
          existing
            ? `Permanently delete "${existing.title}" from the archive? This cannot be undone.`
            : ''
        }
        confirmLabel="Delete permanently"
        isPending={deleteMutation.isPending}
        onConfirm={() => void handleDelete()}
        onClose={() => setConfirmDeleteOpen(false)}
      />
    </>
  )
}
