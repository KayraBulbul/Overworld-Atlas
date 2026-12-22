import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { describeError } from '../api/client'
import {
  formatEventShortDate,
  formatEventTimeRange,
  formatStoryDate,
} from '../api/dateTime'
import { AccountGate } from '../components/content/AccountGate'
import { ConfirmDialog } from '../components/content/ConfirmDialog'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import { FormError } from '../components/forms/FormFeedback'
import { TextField } from '../components/forms/TextField'
import { ToggleButton } from '../components/forms/ToggleButton'
import { AccessDialog } from '../features/access/AccessDialog'
import { useAccessPreview } from '../features/access/accessContext'
import type {
  AccountApplication,
  ApplicationStatus,
} from '../features/applications/applicationsApi'
import {
  useAccountApplications,
  useAdminApplications,
  useWithdrawApplication,
} from '../features/applications/useApplications'
import { discordLoginUrl, roleLabels } from '../features/auth/authApi'
import { useAuth } from '../features/auth/authContext'
import {
  useAccountEvents,
  useAccountStories,
  useLinkMinecraftAccount,
  useLogout,
  useUnlinkMinecraftAccount,
} from '../features/auth/useAuth'
import { useDeleteEvent } from '../features/events/useEvents'
import {
  useAccountScreenshots,
  useDeleteScreenshot,
} from '../features/screenshots/useScreenshots'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { useDeleteStory } from '../features/stories/useStories'
import { useTheme } from '../features/theme/themeContext'

const applicationStatusLabels: Record<ApplicationStatus, string> = {
  pending: 'Pending review',
  approved: 'Approved',
  denied: 'Denied',
  withdrawn: 'Withdrawn',
}

function describeApplicationNotice(code: string): string | null {
  switch (code) {
    case 'submitted':
      return 'Your whitelist application has been submitted and is now pending admin review.'
    case 'already_pending':
      return 'You already have a pending whitelist application under review.'
    case 'already_member':
      return 'You are already an approved GoonSquadSMP member — welcome back!'
    default:
      return null
  }
}

type PendingAction = {
  title: string
  description: string
  confirmLabel: string
  run: () => Promise<unknown>
}

export function AccountPage() {
  const navigate = useNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const { user, isLoading } = useAuth()
  const { openJoinPreview } = useAccessPreview()
  const { theme, setTheme } = useTheme()
  const logoutMutation = useLogout()
  const linkMinecraftMutation = useLinkMinecraftAccount()
  const unlinkMinecraftMutation = useUnlinkMinecraftAccount()
  const withdrawMutation = useWithdrawApplication()
  const deleteStoryMutation = useDeleteStory()
  const deleteEventMutation = useDeleteEvent()
  const deleteScreenshotMutation = useDeleteScreenshot()
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(null)
  const [linkDialogOpen, setLinkDialogOpen] = useState(false)
  const [linkUsername, setLinkUsername] = useState('')
  const [linkError, setLinkError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [applicationNotice, setApplicationNotice] = useState<string | null>(
    null,
  )

  const noticeParam = searchParams.get('applicationNotice')
  useEffect(() => {
    if (!noticeParam) {
      return
    }
    const message = describeApplicationNotice(noticeParam)
    if (message) {
      setApplicationNotice(message)
    }
    const next = new URLSearchParams(searchParams)
    next.delete('applicationNotice')
    setSearchParams(next, { replace: true })
  }, [noticeParam, searchParams, setSearchParams])

  const displayName = user?.discordGlobalName ?? user?.discordUsername ?? ''
  const isMemberOrAdmin = user?.role === 'member' || user?.role === 'admin'
  const isApplicant = user?.role === 'applicant'
  const isAdmin = user?.role === 'admin'

  const storiesQuery = useAccountStories(isMemberOrAdmin)
  const eventsQuery = useAccountEvents(isMemberOrAdmin)
  const screenshotsQuery = useAccountScreenshots(isMemberOrAdmin)
  const applicationsQuery = useAccountApplications(isApplicant)
  const adminPendingQuery = useAdminApplications('pending', isAdmin)

  const pendingCount = adminPendingQuery.data?.pendingCount ?? 0

  function requestDelete(
    kind: string,
    title: string,
    run: () => Promise<unknown>,
  ) {
    setPendingAction({
      title: `Delete ${kind}?`,
      description: `Permanently delete "${title}"? This action cannot be undone.`,
      confirmLabel: 'Delete permanently',
      run,
    })
  }

  function closeLinkDialog() {
    setLinkDialogOpen(false)
    setLinkError(null)
  }

  async function handleLogout() {
    setActionError(null)
    try {
      await logoutMutation.mutateAsync()
      void navigate('/')
    } catch (error) {
      setActionError(
        describeError(error, 'Unable to log out right now. Please try again.'),
      )
    }
  }

  async function handleLinkMinecraftSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setLinkError(null)
    const trimmed = linkUsername.trim()
    if (!trimmed) {
      setLinkError('Enter your Minecraft Java username.')
      return
    }
    try {
      await linkMinecraftMutation.mutateAsync(trimmed)
      closeLinkDialog()
      setLinkUsername('')
    } catch (error) {
      setLinkError(
        describeError(
          error,
          'Unable to link your Minecraft account right now.',
        ),
      )
    }
  }

  async function handleUnlinkMinecraft() {
    setActionError(null)
    try {
      await unlinkMinecraftMutation.mutateAsync()
    } catch (error) {
      setActionError(
        describeError(
          error,
          'Unable to unlink your Minecraft account right now.',
        ),
      )
    }
  }

  async function handleConfirmAction() {
    if (!pendingAction) {
      return
    }
    setActionError(null)
    try {
      await pendingAction.run()
      setPendingAction(null)
    } catch (error) {
      setActionError(
        describeError(error, 'Unable to complete this action right now.'),
      )
    }
  }

  return (
    <>
      <PageMasthead
        title={isApplicant ? 'Application & account' : 'Account & publishing'}
        description={
          isApplicant
            ? 'Track your whitelist application status, Discord identity, and theme preference.'
            : 'Manage your Discord identity, Minecraft link, theme preference, field notes, and scheduled events.'
        }
      />

      <section className="page-shell page-content" aria-label="Account hub">
        {isLoading ? (
          <ContentState
            kind="loading"
            title="Checking session"
            message="Verifying your Overworld Atlas account."
          />
        ) : !user ? (
          <AccountGate
            eyebrow="Member sign-in"
            title="Sign in with Discord to view your account"
            message="Normal Discord login restores an existing community account. It never creates or submits a new server application."
          >
            <a
              className="discord-login-button"
              href={discordLoginUrl('/account')}
            >
              Log In with Discord
            </a>
            <button
              className="secondary-button"
              type="button"
              onClick={() => openJoinPreview()}
            >
              Request Access (Join)
            </button>
          </AccountGate>
        ) : (
          <div className="account-stack">
            {applicationNotice ? (
              <p className="form-success-note" role="status">
                {applicationNotice}
              </p>
            ) : null}

            {isApplicant ? (
              <ApplicantStatusCard
                application={applicationsQuery.data?.latest ?? null}
                isPending={applicationsQuery.isPending}
                isError={applicationsQuery.isError}
                onOpenJoin={() => openJoinPreview()}
                onRequestWithdraw={(app) =>
                  setPendingAction({
                    title: 'Withdraw application?',
                    description: `Withdraw your pending whitelist application for "${app.minecraftUsername}"? You can submit a new application right away.`,
                    confirmLabel: 'Withdraw application',
                    run: () => withdrawMutation.mutateAsync(app.applicationId),
                  })
                }
              />
            ) : null}

            <section
              className="account-card"
              aria-labelledby="account-identity-heading"
            >
              <div className="account-identity-header">
                <div className="account-identity-person">
                  {user.discordAvatarUrl ? (
                    <img
                      className="discord-avatar"
                      src={user.discordAvatarUrl}
                      alt={`${displayName} Discord avatar`}
                      width={56}
                      height={56}
                    />
                  ) : (
                    <span
                      className="discord-avatar discord-avatar-fallback"
                      aria-hidden="true"
                    >
                      {displayName.slice(0, 1).toUpperCase()}
                    </span>
                  )}
                  <div className="account-identity-details">
                    <p className="eyebrow">Discord account</p>
                    <h2 id="account-identity-heading">{displayName}</h2>
                    <div className="account-identity-meta">
                      <p className="account-subtext">@{user.discordUsername}</p>
                      <span className="role-badge" data-role={user.role}>
                        {roleLabels[user.role]}
                      </span>
                    </div>
                  </div>
                </div>

                <button
                  className="secondary-button"
                  type="button"
                  disabled={logoutMutation.isPending}
                  onClick={() => void handleLogout()}
                >
                  {logoutMutation.isPending ? 'Logging out...' : 'Log Out'}
                </button>
              </div>

              <div className="account-meta-grid">
                <div className="account-meta-block">
                  <p className="eyebrow">Linked Minecraft profile</p>
                  {user.player ? (
                    <div className="account-linked-player-row">
                      <div className="account-linked-player">
                        <PlayerHead uuid={user.player.minecraftId} />
                        <strong>{user.player.username}</strong>
                      </div>
                      {isMemberOrAdmin ? (
                        <button
                          className="secondary-button"
                          type="button"
                          disabled={unlinkMinecraftMutation.isPending}
                          onClick={() => void handleUnlinkMinecraft()}
                        >
                          {unlinkMinecraftMutation.isPending
                            ? 'Unlinking...'
                            : 'Unlink'}
                        </button>
                      ) : null}
                    </div>
                  ) : isMemberOrAdmin ? (
                    <div className="account-unlinked-actions">
                      <button
                        className="primary-button"
                        type="button"
                        onClick={() => {
                          setLinkError(null)
                          setLinkUsername('')
                          setLinkDialogOpen(true)
                        }}
                      >
                        Link Minecraft account
                      </button>
                    </div>
                  ) : (
                    <p className="account-unlinked-note">
                      Your Minecraft profile will be linked automatically when
                      an admin approves your application.
                    </p>
                  )}
                </div>

                <div className="account-meta-block account-meta-block-end">
                  <p className="eyebrow">Theme preference</p>
                  <p className="account-subtext">
                    Saved to your account and synced across devices.
                  </p>
                  <div
                    className="theme-choice-group"
                    role="group"
                    aria-label="Account theme preference"
                  >
                    <ToggleButton
                      pressed={theme === 'light'}
                      onClick={() => setTheme('light')}
                    >
                      Light paper
                    </ToggleButton>
                    <ToggleButton
                      pressed={theme === 'dark'}
                      onClick={() => setTheme('dark')}
                    >
                      Dark charcoal
                    </ToggleButton>
                  </div>
                </div>
              </div>
            </section>

            <FormError message={actionError} />

            {isAdmin ? (
              <section
                className="account-card admin-shortcut-card"
                aria-labelledby="admin-shortcut-heading"
              >
                <div className="account-section-header">
                  <div>
                    <p className="eyebrow">Administration</p>
                    <h2 id="admin-shortcut-heading">
                      Whitelist queue &amp; members
                    </h2>
                  </div>
                  <Link className="primary-button" to="/admin">
                    Open Admin Queue
                    {pendingCount > 0 ? ` (${pendingCount})` : ''}
                  </Link>
                </div>
                <p className="account-subtext">
                  Review pending server applications, copy manual whitelist
                  commands, and manage Discord-to-Minecraft member links on the
                  dedicated Admin page.
                </p>
              </section>
            ) : null}

            {isMemberOrAdmin ? (
              <>
                <AccountContentSection
                  noun="stories"
                  eyebrow="Field notes"
                  createPath="/stories/new"
                  createLabel="Write a story"
                  lockedMessage="Link your Minecraft player profile above to write and publish stories."
                  emptyMessage="You have not written any stories or drafts yet."
                  canAuthor={user.canAuthor}
                  query={storiesQuery}
                  items={storiesQuery.data?.stories ?? []}
                >
                  {(story) => {
                    const path = `/stories/${encodeURIComponent(story.slug)}`

                    return (
                      <AccountContentRow
                        key={story.slug}
                        actionPath={`${path}/edit`}
                        actionLabel="Edit"
                        onDelete={() =>
                          requestDelete('story', story.title, () =>
                            deleteStoryMutation.mutateAsync(story.slug),
                          )
                        }
                      >
                        <div>
                          <div className="account-row-badges">
                            <PublishBadge isPublished={story.isPublished} />
                            <span className="account-row-date">
                              {story.publishedAt
                                ? formatStoryDate(story.publishedAt)
                                : 'Not published yet'}
                            </span>
                          </div>
                          <h3>
                            <Link className="editorial-heading-link" to={path}>
                              {story.title}
                            </Link>
                          </h3>
                          <p className="account-subtext">{story.excerpt}</p>
                        </div>
                      </AccountContentRow>
                    )
                  }}
                </AccountContentSection>

                <AccountContentSection
                  noun="events"
                  eyebrow="Community calendar"
                  createPath="/events/new"
                  createLabel="Schedule an event"
                  lockedMessage="Link your Minecraft player profile above to schedule community events."
                  emptyMessage="You have not created any events or drafts yet."
                  canAuthor={user.canAuthor}
                  query={eventsQuery}
                  items={eventsQuery.data?.events ?? []}
                >
                  {(event) => {
                    const path = `/events/${encodeURIComponent(event.slug)}`

                    return (
                      <AccountContentRow
                        key={event.slug}
                        actionPath={`${path}/edit`}
                        actionLabel="Edit"
                        onDelete={() =>
                          requestDelete('event', event.title, () =>
                            deleteEventMutation.mutateAsync(event.slug),
                          )
                        }
                      >
                        <div>
                          <div className="account-row-badges">
                            <PublishBadge isPublished={event.isPublished} />
                            <span
                              className="event-status-badge"
                              data-status={event.status}
                            >
                              {event.status}
                            </span>
                            <span className="account-row-date">
                              {formatEventShortDate(event.startDate)} ·{' '}
                              {formatEventTimeRange(
                                event.startDate,
                                event.endDate,
                              )}
                            </span>
                          </div>
                          <h3>
                            <Link className="editorial-heading-link" to={path}>
                              {event.title}
                            </Link>
                          </h3>
                        </div>
                      </AccountContentRow>
                    )
                  }}
                </AccountContentSection>

                <AccountContentSection
                  noun="screenshots"
                  eyebrow="World gallery"
                  createPath="/screenshots?upload=1"
                  createLabel="Upload screenshot"
                  lockedMessage="Link your Minecraft player profile above to upload screenshots to the gallery."
                  emptyMessage="You have not uploaded any screenshots yet."
                  canAuthor={user.canAuthor}
                  query={screenshotsQuery}
                  items={screenshotsQuery.data?.screenshots ?? []}
                >
                  {(shot) => {
                    const path = `/screenshots?view=${encodeURIComponent(shot.id)}`

                    return (
                      <AccountContentRow
                        key={shot.id}
                        className="account-content-row account-screenshot-row"
                        actionPath={path}
                        actionLabel="View"
                        onDelete={() =>
                          requestDelete('screenshot', shot.title, () =>
                            deleteScreenshotMutation.mutateAsync(shot.id),
                          )
                        }
                      >
                        <div className="account-screenshot-summary">
                          <img
                            className="account-screenshot-thumb"
                            src={shot.thumbUrl}
                            width={shot.width}
                            height={shot.height}
                            loading="lazy"
                            decoding="async"
                            alt={shot.title}
                          />
                          <div>
                            <span className="account-row-date">
                              {formatStoryDate(shot.takenAt)}
                            </span>
                            <h3>
                              <Link
                                className="editorial-heading-link"
                                to={path}
                              >
                                {shot.title}
                              </Link>
                            </h3>
                            {shot.caption ? (
                              <p className="account-subtext">{shot.caption}</p>
                            ) : null}
                          </div>
                        </div>
                      </AccountContentRow>
                    )
                  }}
                </AccountContentSection>
              </>
            ) : null}
          </div>
        )}
      </section>

      <AccessDialog
        open={linkDialogOpen}
        onClose={() => {
          if (!linkMinecraftMutation.isPending) {
            closeLinkDialog()
          }
        }}
        className="link-minecraft-dialog"
        closeLabel="Close Minecraft account dialog"
        titleId="link-minecraft-dialog-title"
        descriptionId="link-minecraft-dialog-description"
      >
        <p className="eyebrow">Minecraft Java Edition</p>
        <h2 id="link-minecraft-dialog-title">Link Minecraft account</h2>
        <p
          className="dialog-description"
          id="link-minecraft-dialog-description"
        >
          Enter your Minecraft Java Edition username to look up your profile via
          Mojang and link it to your account.
        </p>

        <FormError message={linkError} />

        <form
          className="editor-form"
          onSubmit={(e) => void handleLinkMinecraftSubmit(e)}
        >
          <TextField
            label="Minecraft Java username"
            required
            autoComplete="off"
            placeholder="e.g. Spizl"
            value={linkUsername}
            onValueChange={setLinkUsername}
          />
          <div className="confirm-dialog-actions">
            <button
              className="secondary-button"
              type="button"
              disabled={linkMinecraftMutation.isPending}
              onClick={closeLinkDialog}
            >
              Cancel
            </button>
            <button
              className="primary-button"
              type="submit"
              disabled={linkMinecraftMutation.isPending}
            >
              {linkMinecraftMutation.isPending ? 'Linking...' : 'Link account'}
            </button>
          </div>
        </form>
      </AccessDialog>

      <ConfirmDialog
        open={pendingAction !== null}
        title={pendingAction?.title ?? ''}
        description={pendingAction?.description ?? ''}
        confirmLabel={pendingAction?.confirmLabel ?? ''}
        isPending={
          deleteStoryMutation.isPending ||
          deleteEventMutation.isPending ||
          deleteScreenshotMutation.isPending ||
          withdrawMutation.isPending
        }
        onConfirm={() => void handleConfirmAction()}
        onClose={() => setPendingAction(null)}
      />
    </>
  )
}

function PublishBadge({ isPublished }: { isPublished: boolean }) {
  return (
    <span className="publish-badge" data-published={isPublished}>
      {isPublished ? 'Published' : 'Draft'}
    </span>
  )
}

function AccountContentRow({
  className = 'account-content-row',
  actionPath,
  actionLabel,
  onDelete,
  children,
}: {
  className?: string
  actionPath: string
  actionLabel: string
  onDelete: () => void
  children: ReactNode
}) {
  return (
    <article className={className}>
      {children}
      <div className="account-row-actions">
        <Link className="secondary-button" to={actionPath}>
          {actionLabel}
        </Link>
        <button className="danger-button" type="button" onClick={onDelete}>
          Delete
        </button>
      </div>
    </article>
  )
}

function AccountContentSection<T>({
  noun,
  eyebrow,
  createPath,
  createLabel,
  lockedMessage,
  emptyMessage,
  canAuthor,
  query,
  items,
  children,
}: {
  noun: 'stories' | 'events' | 'screenshots'
  eyebrow: string
  createPath: string
  createLabel: string
  lockedMessage: string
  emptyMessage: string
  canAuthor: boolean
  query: { isPending: boolean; isError: boolean }
  items: T[]
  children: (item: T) => ReactNode
}) {
  const headingId = `my-${noun}-heading`

  return (
    <section className="account-card" aria-labelledby={headingId}>
      <div className="account-section-header">
        <div>
          <p className="eyebrow">{eyebrow}</p>
          <h2 id={headingId}>My {noun}</h2>
        </div>
        {canAuthor ? (
          <Link className="primary-button" to={createPath}>
            {createLabel}
          </Link>
        ) : null}
      </div>

      {!canAuthor ? (
        <p className="account-subtext">{lockedMessage}</p>
      ) : query.isPending ? (
        <p className="account-subtext">Loading your {noun}...</p>
      ) : query.isError ? (
        <FormError message={`Unable to load your ${noun} right now.`} />
      ) : items.length === 0 ? (
        <p className="account-subtext">{emptyMessage}</p>
      ) : (
        <div className="account-content-list">{items.map(children)}</div>
      )}
    </section>
  )
}

function ApplicantStatusCard({
  application,
  isPending,
  isError,
  onOpenJoin,
  onRequestWithdraw,
}: {
  application: AccountApplication | null
  isPending: boolean
  isError: boolean
  onOpenJoin: () => void
  onRequestWithdraw: (application: AccountApplication) => void
}) {
  return (
    <section
      className="account-card"
      aria-labelledby="application-status-heading"
    >
      <div className="account-section-header">
        <div>
          <p className="eyebrow">Whitelist status</p>
          <h2 id="application-status-heading">Your application</h2>
        </div>
        {application ? (
          <span
            className="application-status-badge"
            data-status={application.status}
          >
            {applicationStatusLabels[application.status]}
          </span>
        ) : null}
      </div>

      {isPending ? (
        <p className="account-subtext">Loading your application status...</p>
      ) : isError ? (
        <FormError message="Unable to load your application status right now." />
      ) : !application ? (
        <div className="applicant-status-body">
          <p className="account-subtext">
            You do not have an active whitelist application yet. Submit your
            Minecraft Java username and a short introduction to request access.
          </p>
          <div>
            <button
              className="primary-button"
              type="button"
              onClick={onOpenJoin}
            >
              Submit application
            </button>
          </div>
        </div>
      ) : (
        <div className="applicant-status-body">
          <div className="applicant-status-summary">
            {application.minecraftUuid ? (
              <PlayerHead uuid={application.minecraftUuid} />
            ) : null}
            <div>
              <strong>{application.minecraftUsername}</strong>
              <p className="account-subtext">
                Submitted {formatStoryDate(application.createdAt)}
                {application.reviewedAt
                  ? ` · Reviewed ${formatStoryDate(application.reviewedAt)}`
                  : ''}
              </p>
            </div>
          </div>

          <p className="admin-application-intro">{application.introduction}</p>

          {application.status === 'pending' ? (
            <>
              <p className="account-subtext">
                An admin reviews whitelist requests manually. Once approved,
                your account will automatically upgrade to Member and link your
                Minecraft profile.
              </p>
              <div className="account-row-actions">
                <button
                  className="secondary-button"
                  type="button"
                  onClick={() => onRequestWithdraw(application)}
                >
                  Withdraw application
                </button>
              </div>
            </>
          ) : application.status === 'denied' ? (
            <>
              {application.decisionReason ? (
                <div className="application-decision-reason" role="note">
                  <strong>Reason:</strong> {application.decisionReason}
                </div>
              ) : null}
              <p className="account-subtext">
                Your previous application was not approved. You can submit an
                updated application whenever you are ready.
              </p>
              <div className="account-row-actions">
                <button
                  className="primary-button"
                  type="button"
                  onClick={onOpenJoin}
                >
                  Apply again
                </button>
              </div>
            </>
          ) : application.status === 'withdrawn' ? (
            <>
              <p className="account-subtext">
                You withdrew this application. Submit a new one whenever you are
                ready.
              </p>
              <div className="account-row-actions">
                <button
                  className="primary-button"
                  type="button"
                  onClick={onOpenJoin}
                >
                  Submit a new application
                </button>
              </div>
            </>
          ) : (
            <p className="account-subtext">
              Your application was approved! Refresh the page if your member
              tools have not appeared yet.
            </p>
          )}
        </div>
      )}
    </section>
  )
}
