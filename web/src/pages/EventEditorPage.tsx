import { useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { describeError } from '../api/client'
import { melbourneInputToUtcIso, utcIsoToMelbourneInput } from '../api/dateTime'
import { EditorForm, EditorShell } from '../components/content/EditorShell'
import { TextField } from '../components/forms/TextField'
import type { EventDetail } from '../features/events/eventsApi'
import {
  useCreateEvent,
  useDeleteEvent,
  useEvent,
  useUpdateEvent,
} from '../features/events/useEvents'

export function EventEditorPage() {
  const { slug = '' } = useParams()

  return (
    <EditorShell
      noun="event"
      createTitle="Schedule an event"
      editTitle="Update event"
      description="Plan expeditions, project nights, and server gatherings for the community calendar."
      loginTitle="Log in to create or edit events"
      loginMessage="Sign in with your linked Discord account to manage calendar entries."
      profileEyebrow="Organiser profile required"
      profileTitle="Cannot schedule events yet"
      applicantMessage="Only whitelisted Members and Admins can schedule events."
      unlinkedMessage="Link your Minecraft player profile on your Account page before creating an event."
      loadingMessage="Fetching the event details for editing."
      deniedMessage="Only the event organiser or an admin can modify this entry."
      slug={slug}
      query={useEvent(slug)}
    >
      {(event) => (
        <EventEditorForm key={event?.slug ?? 'new'} existing={event} />
      )}
    </EditorShell>
  )
}

function EventEditorForm({ existing }: { existing?: EventDetail }) {
  const navigate = useNavigate()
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
      const saved = existing
        ? await updateMutation.mutateAsync(payload)
        : await createMutation.mutateAsync(payload)
      void navigate(`/events/${encodeURIComponent(saved.slug)}`)
    } catch (error) {
      setErrorMessage(
        describeError(error, 'Unable to save this event right now.'),
      )
    }
  }

  return (
    <EditorForm
      noun="event"
      existing={existing}
      collection="calendar"
      isSaving={isSaving}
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
        placeholder="e.g. Nether Hub Highway Build Night"
        value={title}
        onValueChange={setTitle}
      />

      <div className="editor-field-grid">
        <TextField
          label="Start (Australia/Melbourne)"
          type="datetime-local"
          required
          value={startLocal}
          onValueChange={setStartLocal}
        />
        <TextField
          label="End (Australia/Melbourne, optional)"
          type="datetime-local"
          value={endLocal}
          onValueChange={setEndLocal}
        />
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
    </EditorForm>
  )
}
