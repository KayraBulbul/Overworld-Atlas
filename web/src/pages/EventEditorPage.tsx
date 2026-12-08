import { useState, type FormEvent } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import { melbourneInputToUtcIso, utcIsoToMelbourneInput } from '../api/dateTime'
import { ConfirmDialog } from '../components/content/ConfirmDialog'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { discordLoginUrl } from '../features/auth/authApi'
import { useAuth } from '../features/auth/authContext'
import type { EventDetail } from '../features/events/eventsApi'
import {
  useCreateEvent,
  useDeleteEvent,
  useEvent,
  useUpdateEvent,
} from '../features/events/useEvents'

export function EventEditorPage() {
  const { slug = '' } = useParams()
  const isEditing = slug.length > 0
  const { user, isLoading: authLoading } = useAuth()
  const eventQuery = useEvent(slug)

  return (
    <>
      <PageMasthead
        index="04"
        eyebrow={isEditing ? 'Edit event' : 'New event'}
        title={isEditing ? 'Update event' : 'Schedule an event'}
        description="Plan expeditions, project nights, and server gatherings for the community calendar."
        note="Enter start and end times in Australia/Melbourne time (AEST/AEDT)."
      />

      <section className="page-shell page-content" aria-label="Event editor">
        {authLoading ? (
          <ContentState
            kind="loading"
            title="Checking permissions"
            message="Verifying your member session."
          />
        ) : !user ? (
          <div className="account-gate">
            <p className="eyebrow">Member sign-in required</p>
            <h2>Log in to create or edit events</h2>
            <p>
              Sign in with your linked Discord account to manage calendar
              entries.
            </p>
            <div className="account-gate-actions">
              <a
                className="discord-login-button"
                href={discordLoginUrl(
                  isEditing
                    ? `/events/${encodeURIComponent(slug)}/edit`
                    : '/events/new',
                )}
              >
                Log In with Discord
              </a>
              <Link className="secondary-button" to="/events">
                Back to events
              </Link>
            </div>
          </div>
        ) : !isEditing && !user.canAuthor ? (
          <div className="account-gate">
            <p className="eyebrow">Organiser profile required</p>
            <h2>Cannot schedule events yet</h2>
            <p>
              {user.role === 'applicant'
                ? 'Only whitelisted Members and Admins can schedule events.'
                : 'Link your Minecraft player profile on your Account page before creating an event.'}
            </p>
            <div className="account-gate-actions">
              <Link className="primary-button" to="/account">
                Go to Account
              </Link>
              <Link className="secondary-button" to="/events">
                Back to events
              </Link>
            </div>
          </div>
        ) : isEditing && eventQuery.isPending ? (
          <ContentState
            kind="loading"
            title="Loading event"
            message="Fetching the event details for editing."
          />
        ) : isEditing && (eventQuery.isError || !eventQuery.data) ? (
          <ContentState
            kind="error"
            title="Event not available"
            message="This event could not be loaded or does not exist."
            actionLabel="Back to events"
            onAction={() => window.history.back()}
          />
        ) : isEditing && !eventQuery.data?.canManage ? (
          <div className="account-gate">
            <p className="eyebrow">Permission denied</p>
            <h2>You cannot edit this event</h2>
            <p>Only the event organiser or an admin can modify this entry.</p>
            <div className="account-gate-actions">
              <Link
                className="secondary-button"
                to={`/events/${encodeURIComponent(slug)}`}
              >
                Return to event
              </Link>
            </div>
          </div>
        ) : (
          <EventEditorForm
            key={isEditing ? eventQuery.data?.slug : 'new'}
            existing={isEditing ? eventQuery.data : undefined}
          />
        )}
      </section>
    </>
  )
}

function EventEditorForm({ existing }: { existing?: EventDetail }) {
  const navigate = useNavigate()
  const isEditing = Boolean(existing)
  const createMutation = useCreateEvent()
  const updateMutation = useUpdateEvent(existing?.slug ?? '')
  const deleteMutation = useDeleteEvent()

  const [title, setTitle] = useState(existing?.title ?? '')
  const [startLocal, setStartLocal] = useState(
    utcIsoToMelbourneInput(existing?.startDate ?? null),
  )
  const [endLocal, setEndLocal] = useState(
    utcIsoToMelbourneInput(existing?.endDate ?? null),
  )
  const [description, setDescription] = useState(existing?.description ?? '')
  const [errorMessage, setErrorMessage] = useState<string | null>(null)
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)

  const isSaving = createMutation.isPending || updateMutation.isPending

  async function save(isPublished: boolean) {
    setErrorMessage(null)

    const trimmedTitle = title.trim()
    const trimmedDesc = description.trim()
    if (trimmedTitle.length < 3) {
      setErrorMessage('Title must be at least 3 characters.')
      return
    }
    if (trimmedDesc.length < 10) {
      setErrorMessage('Description must be at least 10 characters.')
      return
    }

    const startDate = melbourneInputToUtcIso(startLocal)
    if (!startDate) {
      setErrorMessage('Please enter a valid start date and time.')
      return
    }

    let endDate: string | null = null
    if (endLocal.trim() !== '') {
      endDate = melbourneInputToUtcIso(endLocal)
      if (!endDate) {
        setErrorMessage('Please enter a valid end date and time.')
        return
      }
      if (new Date(endDate).getTime() <= new Date(startDate).getTime()) {
        setErrorMessage('End date must be after start date.')
        return
      }
    }

    const payload = {
      title: trimmedTitle,
      description: trimmedDesc,
      startDate,
      endDate,
      isPublished,
    }

    try {
      const saved = isEditing
        ? await updateMutation.mutateAsync(payload)
        : await createMutation.mutateAsync(payload)
      void navigate(`/events/${encodeURIComponent(saved.slug)}`)
    } catch (error) {
      setErrorMessage(
        error instanceof ApiError
          ? error.message
          : 'Unable to save this event right now.',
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
          : 'Unable to delete this event right now.',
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
              Slug: <code>/events/{existing.slug}</code> (fixed)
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
            placeholder="e.g. Nether Hub Highway Build Night"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
          />
        </label>

        <div className="editor-field-grid">
          <label className="editor-field">
            <span>Start (Australia/Melbourne)</span>
            <input
              type="datetime-local"
              required
              value={startLocal}
              onChange={(e) => setStartLocal(e.target.value)}
            />
          </label>
          <label className="editor-field">
            <span>End (Australia/Melbourne, optional)</span>
            <input
              type="datetime-local"
              value={endLocal}
              onChange={(e) => setEndLocal(e.target.value)}
            />
          </label>
        </div>

        <label className="editor-field">
          <span>Event description</span>
          <textarea
            required
            minLength={10}
            maxLength={15000}
            rows={10}
            placeholder="Share meeting coordinates, supplies to bring, and plans. Separate paragraphs with a blank line."
            value={description}
            onChange={(e) => setDescription(e.target.value)}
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
                {isSaving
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
                {existing?.isPublished ? 'Unpublish to draft' : 'Publish event'}
              </button>
              <Link
                className="secondary-button"
                to={`/events/${encodeURIComponent(existing?.slug ?? '')}`}
              >
                Cancel
              </Link>
              <button
                className="danger-button editor-delete-button"
                type="button"
                disabled={isSaving || deleteMutation.isPending}
                onClick={() => setConfirmDeleteOpen(true)}
              >
                Delete event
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
                {isSaving ? 'Publishing...' : 'Publish event'}
              </button>
              <button
                className="secondary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void save(false)}
              >
                Save as draft
              </button>
              <Link className="secondary-button" to="/events">
                Cancel
              </Link>
            </>
          )}
        </div>
      </form>

      <ConfirmDialog
        open={confirmDeleteOpen}
        title="Delete this event?"
        description={
          existing
            ? `Permanently delete "${existing.title}" from the calendar? This cannot be undone.`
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
