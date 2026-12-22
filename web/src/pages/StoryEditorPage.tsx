import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { EditorForm, EditorShell } from '../components/content/EditorShell'
import { TextField } from '../components/forms/TextField'
import type { StoryDetail } from '../features/stories/storiesApi'
import {
  useCreateStory,
  useDeleteStory,
  useStory,
  useUpdateStory,
} from '../features/stories/useStories'
import { describeImageFile } from '../features/uploads/imageProcessing'
import type { UploadStage } from '../features/uploads/uploadsApi'
import { useImageUpload } from '../features/uploads/useImageUpload'

export function StoryEditorPage() {
  const { slug = '' } = useParams()

  return (
    <EditorShell
      noun="story"
      createTitle="Write a story"
      editTitle="Revise story"
      description="Record build journals, expedition notes, and server history in plain-text paragraphs."
      loginTitle="Log in to write or edit stories"
      loginMessage="Sign in with your linked Discord account to publish entries."
      profileEyebrow="Author profile required"
      profileTitle="Cannot publish stories yet"
      applicantMessage="Only whitelisted Members and Admins can publish stories."
      unlinkedMessage="Link your Minecraft player profile on your Account page before writing a story."
      loadingMessage="Fetching the entry for editing."
      deniedMessage="Only the story author or an admin can modify this entry."
      slug={slug}
      query={useStory(slug)}
    >
      {(story) => (
        <StoryEditorForm key={story?.slug ?? 'new'} existing={story} />
      )}
    </EditorShell>
  )
}

function StoryEditorForm({ existing }: { existing?: StoryDetail }) {
  const navigate = useNavigate()
  const createMutation = useCreateStory()
  const updateMutation = useUpdateStory(existing?.slug ?? '')
  const deleteMutation = useDeleteStory()

  const [title, setTitle] = useState(existing?.title ?? '')
  const [excerpt, setExcerpt] = useState(
    existing?.excerptIsAuto ? '' : (existing?.excerpt ?? ''),
  )
  const [body, setBody] = useState(existing?.body ?? '')
  const cover = useImageUpload('story_cover')
  const [removeCover, setRemoveCover] = useState(false)
  const [uploadStage, setUploadStage] = useState<UploadStage | null>(null)
  const [errorMessage, setErrorMessage] = useState<string | null>(null)

  const existingCover = !removeCover ? (existing?.coverImage ?? null) : null
  const activeCoverSrc = cover.previewUrl ?? existingCover?.thumbUrl ?? null
  const isSaving =
    uploadStage !== null || createMutation.isPending || updateMutation.isPending

  function handleCoverSelect(file: File | null) {
    const error = cover.selectFile(file)
    setErrorMessage(error)
    if (file && !error) {
      setRemoveCover(false)
    }
  }

  function handleCoverClear() {
    cover.clear()
    if (existing?.coverImage) {
      setRemoveCover(true)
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
      const coverUploadId = cover.file
        ? await cover.upload(cover.file, setUploadStage)
        : undefined
      setUploadStage(null)

      const payload = {
        title: trimmedTitle,
        excerpt: excerpt.trim() || undefined,
        body: trimmedBody,
        isPublished,
        coverUploadId,
        removeCover: !coverUploadId && removeCover ? true : undefined,
      }

      const saved = existing
        ? await updateMutation.mutateAsync(payload)
        : await createMutation.mutateAsync(payload)
      cover.forgetUpload()
      void navigate(`/stories/${encodeURIComponent(saved.slug)}`)
    } catch (error) {
      setUploadStage(null)
      setErrorMessage(
        cover.handleUploadError(error, 'Unable to save this story right now.'),
      )
    }
  }

  return (
    <EditorForm
      noun="story"
      existing={existing}
      collection="archive"
      isSaving={isSaving}
      savingLabel={uploadStage ? 'Uploading cover...' : undefined}
      errorMessage={errorMessage}
      onError={setErrorMessage}
      onSave={save}
      deleteMutation={deleteMutation}
    >
      <TextField
        label="Title"
        required
        minLength={3}
        maxLength={160}
        placeholder="e.g. Crossing the Pale Sea at Dusk"
        value={title}
        onValueChange={setTitle}
      />

      <TextField
        label="Excerpt (optional)"
        maxLength={400}
        placeholder="Leave blank to auto-generate from the opening paragraph"
        value={excerpt}
        onValueChange={setExcerpt}
      />

      <div className="editor-field">
        <span>Cover image (optional)</span>
        <div className="story-cover-picker">
          <input
            ref={cover.inputRef}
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
                  {cover.file
                    ? describeImageFile(cover.file)
                    : 'Current story cover'}
                </span>
                <div className="story-cover-actions">
                  <button
                    className="secondary-button"
                    type="button"
                    disabled={isSaving}
                    onClick={() => cover.inputRef.current?.click()}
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
    </EditorForm>
  )
}
