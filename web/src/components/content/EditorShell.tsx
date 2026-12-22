import { useState, type ReactNode } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { describeError } from '../../api/client'
import { discordLoginUrl } from '../../features/auth/authApi'
import { useAuth } from '../../features/auth/authContext'
import { FormError } from '../forms/FormFeedback'
import { AccountGate } from './AccountGate'
import { ConfirmDialog } from './ConfirmDialog'
import { ContentState } from './ContentState'
import { PageMasthead } from './PageMasthead'

type EditorNoun = 'story' | 'event'

const archivePaths = { story: '/stories', event: '/events' } as const
const nounLabels = { story: 'Story', event: 'Event' } as const

type EditorShellProps<T> = {
  noun: EditorNoun
  createTitle: string
  editTitle: string
  description: string
  loginTitle: string
  loginMessage: string
  profileEyebrow: string
  profileTitle: string
  applicantMessage: string
  unlinkedMessage: string
  loadingMessage: string
  deniedMessage: string
  slug: string
  query: { data: T | undefined; isPending: boolean; isError: boolean }
  children: (existing?: T) => ReactNode
}

export function EditorShell<T extends { canManage?: boolean }>({
  noun,
  slug,
  query,
  children,
  ...copy
}: EditorShellProps<T>) {
  const isEditing = slug.length > 0
  const { user, isLoading } = useAuth()
  const archivePath = archivePaths[noun]
  const itemPath = `${archivePath}/${encodeURIComponent(slug)}`
  const backLabel = `Back to ${archivePath.slice(1)}`

  return (
    <>
      <PageMasthead
        title={isEditing ? copy.editTitle : copy.createTitle}
        description={copy.description}
      />

      <section
        className="page-shell page-content"
        aria-label={`${nounLabels[noun]} editor`}
      >
        {isLoading ? (
          <ContentState
            kind="loading"
            title="Checking permissions"
            message="Verifying your member session."
          />
        ) : !user ? (
          <AccountGate
            eyebrow="Member sign-in required"
            title={copy.loginTitle}
            message={copy.loginMessage}
          >
            <a
              className="discord-login-button"
              href={discordLoginUrl(
                isEditing ? `${itemPath}/edit` : `${archivePath}/new`,
              )}
            >
              Log In with Discord
            </a>
            <Link className="secondary-button" to={archivePath}>
              {backLabel}
            </Link>
          </AccountGate>
        ) : !isEditing && !user.canAuthor ? (
          <AccountGate
            eyebrow={copy.profileEyebrow}
            title={copy.profileTitle}
            message={
              user.role === 'applicant'
                ? copy.applicantMessage
                : copy.unlinkedMessage
            }
          >
            <Link className="primary-button" to="/account">
              Go to Account
            </Link>
            <Link className="secondary-button" to={archivePath}>
              {backLabel}
            </Link>
          </AccountGate>
        ) : !isEditing ? (
          children()
        ) : query.isPending ? (
          <ContentState
            kind="loading"
            title={`Loading ${noun}`}
            message={copy.loadingMessage}
          />
        ) : query.isError || !query.data ? (
          <ContentState
            kind="error"
            title={`${nounLabels[noun]} not available`}
            message={`This ${noun} could not be loaded or does not exist.`}
            actionLabel={backLabel}
            onAction={() => window.history.back()}
          />
        ) : !query.data.canManage ? (
          <AccountGate
            eyebrow="Permission denied"
            title={`You cannot edit this ${noun}`}
            message={copy.deniedMessage}
          >
            <Link className="secondary-button" to={itemPath}>
              Return to {noun}
            </Link>
          </AccountGate>
        ) : (
          children(query.data)
        )}
      </section>
    </>
  )
}

type EditorFormProps = {
  noun: EditorNoun
  existing?: { slug: string; title: string; isPublished?: boolean }
  collection: string
  isSaving: boolean
  savingLabel?: string
  errorMessage: string | null
  onError: (message: string | null) => void
  onSave: (isPublished: boolean) => Promise<void>
  deleteMutation: {
    mutateAsync: (slug: string) => Promise<unknown>
    isPending: boolean
  }
  children: ReactNode
}

export function EditorForm({
  noun,
  existing,
  collection,
  isSaving,
  savingLabel,
  errorMessage,
  onError,
  onSave,
  deleteMutation,
  children,
}: EditorFormProps) {
  const navigate = useNavigate()
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false)
  const archivePath = archivePaths[noun]
  const isPublished = existing?.isPublished

  async function handleDelete(slug: string) {
    onError(null)
    try {
      await deleteMutation.mutateAsync(slug)
      void navigate('/account')
    } catch (error) {
      setConfirmDeleteOpen(false)
      onError(describeError(error, `Unable to delete this ${noun} right now.`))
    }
  }

  return (
    <>
      <form
        className="editor-card editor-form"
        onSubmit={(event) => {
          event.preventDefault()
          void onSave(isPublished ?? true)
        }}
      >
        {existing ? (
          <div className="editor-status-bar">
            <span
              className="publish-badge"
              data-published={Boolean(isPublished)}
            >
              {isPublished ? 'Published' : 'Draft'}
            </span>
            <span className="account-subtext">
              Slug:{' '}
              <code>
                {archivePath}/{existing.slug}
              </code>{' '}
              (fixed)
            </span>
          </div>
        ) : null}

        <FormError message={errorMessage} />

        {children}

        <div className="editor-actions">
          {existing ? (
            <>
              <button
                className="primary-button"
                type="submit"
                disabled={isSaving}
              >
                {isSaving
                  ? (savingLabel ?? 'Saving...')
                  : isPublished
                    ? 'Save published changes'
                    : 'Save draft'}
              </button>
              <button
                className="secondary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void onSave(!isPublished)}
              >
                {isPublished ? 'Unpublish to draft' : `Publish ${noun}`}
              </button>
              <Link
                className="secondary-button"
                to={`${archivePath}/${encodeURIComponent(existing.slug)}`}
              >
                Cancel
              </Link>
              <button
                className="danger-button editor-delete-button"
                type="button"
                disabled={isSaving || deleteMutation.isPending}
                onClick={() => setConfirmDeleteOpen(true)}
              >
                Delete {noun}
              </button>
            </>
          ) : (
            <>
              <button
                className="primary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void onSave(true)}
              >
                {isSaving
                  ? (savingLabel ?? 'Publishing...')
                  : `Publish ${noun}`}
              </button>
              <button
                className="secondary-button"
                type="button"
                disabled={isSaving}
                onClick={() => void onSave(false)}
              >
                Save as draft
              </button>
              <Link className="secondary-button" to={archivePath}>
                Cancel
              </Link>
            </>
          )}
        </div>
      </form>

      {existing ? (
        <ConfirmDialog
          open={confirmDeleteOpen}
          title={`Delete this ${noun}?`}
          description={`Permanently delete "${existing.title}" from the ${collection}? This cannot be undone.`}
          confirmLabel="Delete permanently"
          isPending={deleteMutation.isPending}
          onConfirm={() => void handleDelete(existing.slug)}
          onClose={() => setConfirmDeleteOpen(false)}
        />
      ) : null}
    </>
  )
}
