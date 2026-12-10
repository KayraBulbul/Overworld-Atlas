import { useEffect, useState, type FormEvent } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { ApiError } from '../api/client'
import {
  formatEventShortDate,
  formatEventTimeRange,
  formatStoryDate,
} from '../api/dateTime'
import { ConfirmDialog } from '../components/content/ConfirmDialog'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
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
import { discordLoginUrl, type UserRole } from '../features/auth/authApi'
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

const roleLabels: Record<UserRole, string> = {
  applicant: 'Applicant',
  member: 'Member',
  admin: 'Admin',
}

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

type PendingDelete =
  | { kind: 'story'; slug: string; title: string }
  | { kind: 'event'; slug: string; title: string }
  | { kind: 'screenshot'; id: string; title: string }
  | { kind: 'withdraw'; applicationId: string; minecraftUsername: string }
  | null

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
  const [pendingDelete, setPendingDelete] = useState<PendingDelete>(null)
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

  const isMemberOrAdmin = user?.role === 'member' || user?.role === 'admin'
  const isApplicant = user?.role === 'applicant'
  const isAdmin = user?.role === 'admin'

  const storiesQuery = useAccountStories(Boolean(isMemberOrAdmin))
  const eventsQuery = useAccountEvents(Boolean(isMemberOrAdmin))
  const screenshotsQuery = useAccountScreenshots(Boolean(isMemberOrAdmin))
  const applicationsQuery = useAccountApplications(Boolean(isApplicant))
  const adminPendingQuery = useAdminApplications('pending', Boolean(isAdmin))

  const latestApplication = applicationsQuery.data?.latest ?? null

  async function handleLogout() {
    setActionError(null)
    try {
      await logoutMutation.mutateAsync()
      void navigate('/')
    } catch (error) {
      setActionError(
        error instanceof ApiError
          ? error.message
          : 'Unable to log out right now. Please try again.',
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
      setLinkDialogOpen(false)
      setLinkUsername('')
      setLinkError(null)
    } catch (error) {
      setLinkError(
        error instanceof ApiError
          ? error.message
          : 'Unable to link your Minecraft account right now.',
      )
    }
  }

  async function handleUnlinkMinecraft() {
    setActionError(null)
    try {
      await unlinkMinecraftMutation.mutateAsync()
    } catch (error) {
      setActionError(
        error instanceof ApiError
          ? error.message
          : 'Unable to unlink your Minecraft account right now.',
      )
    }
  }

  async function handleConfirmDelete() {
    if (!pendingDelete) {
      return
    }
    setActionError(null)
    try {
      if (pendingDelete.kind === 'story') {
        await deleteStoryMutation.mutateAsync(pendingDelete.slug)
      } else if (pendingDelete.kind === 'event') {
        await deleteEventMutation.mutateAsync(pendingDelete.slug)
      } else if (pendingDelete.kind === 'screenshot') {
        await deleteScreenshotMutation.mutateAsync(pendingDelete.id)
      } else {
        await withdrawMutation.mutateAsync(pendingDelete.applicationId)
      }
      setPendingDelete(null)
    } catch (error) {
      setActionError(
        error instanceof ApiError
          ? error.message
          : 'Unable to complete this action right now.',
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
          <div className="account-gate">
            <p className="eyebrow">Member sign-in</p>
            <h2>Sign in with Discord to view your account</h2>
            <p>
              Normal Discord login restores an existing community account. It
              never creates or submits a new server application.
            </p>
            <div className="account-gate-actions">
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
            </div>
          </div>
        ) : (
          <div className="account-stack">
            {applicationNotice ? (
              <p className="form-success-note" role="status">
                {applicationNotice}
              </p>
            ) : null}

            {isApplicant ? (
              <ApplicantStatusCard
                application={latestApplication}
                isPending={applicationsQuery.isPending}
                isError={applicationsQuery.isError}
                onOpenJoin={() => openJoinPreview()}
                onRequestWithdraw={(app) =>
                  setPendingDelete({
                    kind: 'withdraw',
                    applicationId: app.applicationId,
                    minecraftUsername: app.minecraftUsername,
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
                      alt={`${user.discordGlobalName ?? user.discordUsername} Discord avatar`}
                      width={56}
                      height={56}
                    />
                  ) : (
                    <span
                      className="discord-avatar discord-avatar-fallback"
                      aria-hidden="true"
                    >
                      {(user.discordGlobalName ?? user.discordUsername)
                        .slice(0, 1)
                        .toUpperCase()}
                    </span>
                  )}
                  <div className="account-identity-details">
                    <p className="eyebrow">Discord account</p>
                    <h2 id="account-identity-heading">
                      {user.discordGlobalName ?? user.discordUsername}
                    </h2>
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
                    <button
                      className="secondary-button"
                      type="button"
                      aria-pressed={theme === 'light'}
                      data-active={theme === 'light'}
                      onClick={() => setTheme('light')}
                    >
                      Light paper
                    </button>
                    <button
                      className="secondary-button"
                      type="button"
                      aria-pressed={theme === 'dark'}
                      data-active={theme === 'dark'}
                      onClick={() => setTheme('dark')}
                    >
                      Dark charcoal
                    </button>
                  </div>
                </div>
              </div>
            </section>

            {actionError ? (
              <p className="form-error" role="alert">
                {actionError}
              </p>
            ) : null}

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
                    {(adminPendingQuery.data?.pendingCount ?? 0) > 0
                      ? ` (${adminPendingQuery.data?.pendingCount})`
                      : ''}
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
                <section
                  className="account-card"
                  aria-labelledby="my-stories-heading"
                >
                  <div className="account-section-header">
                    <div>
                      <p className="eyebrow">Field notes</p>
                      <h2 id="my-stories-heading">My stories</h2>
                    </div>
                    {user.canAuthor ? (
                      <Link className="primary-button" to="/stories/new">
                        Write a story
                      </Link>
                    ) : null}
                  </div>

                  {!user.canAuthor ? (
                    <p className="account-subtext">
                      Link your Minecraft player profile above to write and
                      publish stories.
                    </p>
                  ) : storiesQuery.isPending ? (
                    <p className="account-subtext">Loading your stories...</p>
                  ) : storiesQuery.isError ? (
                    <p className="form-error" role="alert">
                      Unable to load your stories right now.
                    </p>
                  ) : (storiesQuery.data?.stories.length ?? 0) === 0 ? (
                    <p className="account-subtext">
                      You have not written any stories or drafts yet.
                    </p>
                  ) : (
                    <div className="account-content-list">
                      {storiesQuery.data?.stories.map((story) => (
                        <article
                          className="account-content-row"
                          key={story.slug}
                        >
                          <div>
                            <div className="account-row-badges">
                              <span
                                className="publish-badge"
                                data-published={story.isPublished}
                              >
                                {story.isPublished ? 'Published' : 'Draft'}
                              </span>
                              <span className="account-row-date">
                                {story.publishedAt
                                  ? formatStoryDate(story.publishedAt)
                                  : 'Not published yet'}
                              </span>
                            </div>
                            <h3>
                              <Link
                                className="editorial-heading-link"
                                to={`/stories/${encodeURIComponent(story.slug)}`}
                              >
                                {story.title}
                              </Link>
                            </h3>
                            <p className="account-subtext">{story.excerpt}</p>
                          </div>
                          <div className="account-row-actions">
                            <Link
                              className="secondary-button"
                              to={`/stories/${encodeURIComponent(story.slug)}/edit`}
                            >
                              Edit
                            </Link>
                            <button
                              className="danger-button"
                              type="button"
                              onClick={() =>
                                setPendingDelete({
                                  kind: 'story',
                                  slug: story.slug,
                                  title: story.title,
                                })
                              }
                            >
                              Delete
                            </button>
                          </div>
                        </article>
                      ))}
                    </div>
                  )}
                </section>

                <section
                  className="account-card"
                  aria-labelledby="my-events-heading"
                >
                  <div className="account-section-header">
                    <div>
                      <p className="eyebrow">Community calendar</p>
                      <h2 id="my-events-heading">My events</h2>
                    </div>
                    {user.canAuthor ? (
                      <Link className="primary-button" to="/events/new">
                        Schedule an event
                      </Link>
                    ) : null}
                  </div>

                  {!user.canAuthor ? (
                    <p className="account-subtext">
                      Link your Minecraft player profile above to schedule
                      community events.
                    </p>
                  ) : eventsQuery.isPending ? (
                    <p className="account-subtext">Loading your events...</p>
                  ) : eventsQuery.isError ? (
                    <p className="form-error" role="alert">
                      Unable to load your events right now.
                    </p>
                  ) : (eventsQuery.data?.events.length ?? 0) === 0 ? (
                    <p className="account-subtext">
                      You have not created any events or drafts yet.
                    </p>
                  ) : (
                    <div className="account-content-list">
                      {eventsQuery.data?.events.map((event) => (
                        <article
                          className="account-content-row"
                          key={event.slug}
                        >
                          <div>
                            <div className="account-row-badges">
                              <span
                                className="publish-badge"
                                data-published={event.isPublished}
                              >
                                {event.isPublished ? 'Published' : 'Draft'}
                              </span>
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
                              <Link
                                className="editorial-heading-link"
                                to={`/events/${encodeURIComponent(event.slug)}`}
                              >
                                {event.title}
                              </Link>
                            </h3>
                          </div>
                          <div className="account-row-actions">
                            <Link
                              className="secondary-button"
                              to={`/events/${encodeURIComponent(event.slug)}/edit`}
                            >
                              Edit
                            </Link>
                            <button
                              className="danger-button"
                              type="button"
                              onClick={() =>
                                setPendingDelete({
                                  kind: 'event',
                                  slug: event.slug,
                                  title: event.title,
                                })
                              }
                            >
                              Delete
                            </button>
                          </div>
                        </article>
                      ))}
                    </div>
                  )}
                </section>

                <section
                  className="account-card"
                  aria-labelledby="my-screenshots-heading"
                >
                  <div className="account-section-header">
                    <div>
                      <p className="eyebrow">World gallery</p>
                      <h2 id="my-screenshots-heading">My screenshots</h2>
                    </div>
                    {user.canAuthor ? (
                      <Link
                        className="primary-button"
                        to="/screenshots?upload=1"
                      >
                        Upload screenshot
                      </Link>
                    ) : null}
                  </div>

                  {!user.canAuthor ? (
                    <p className="account-subtext">
                      Link your Minecraft player profile above to upload
                      screenshots to the gallery.
                    </p>
                  ) : screenshotsQuery.isPending ? (
                    <p className="account-subtext">
                      Loading your screenshots...
                    </p>
                  ) : screenshotsQuery.isError ? (
                    <p className="form-error" role="alert">
                      Unable to load your screenshots right now.
                    </p>
                  ) : (screenshotsQuery.data?.screenshots.length ?? 0) === 0 ? (
                    <p className="account-subtext">
                      You have not uploaded any screenshots yet.
                    </p>
                  ) : (
                    <div className="account-content-list">
                      {screenshotsQuery.data?.screenshots.map((shot) => (
                        <article
                          className="account-content-row account-screenshot-row"
                          key={shot.id}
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
                                  to={`/screenshots?view=${encodeURIComponent(shot.id)}`}
                                >
                                  {shot.title}
                                </Link>
                              </h3>
                              {shot.caption ? (
                                <p className="account-subtext">
                                  {shot.caption}
                                </p>
                              ) : null}
                            </div>
                          </div>
                          <div className="account-row-actions">
                            <Link
                              className="secondary-button"
                              to={`/screenshots?view=${encodeURIComponent(shot.id)}`}
                            >
                              View
                            </Link>
                            <button
                              className="danger-button"
                              type="button"
                              onClick={() =>
                                setPendingDelete({
                                  kind: 'screenshot',
                                  id: shot.id,
                                  title: shot.title,
                                })
                              }
                            >
                              Delete
                            </button>
                          </div>
                        </article>
                      ))}
                    </div>
                  )}
                </section>
              </>
            ) : null}
          </div>
        )}
      </section>

      <AccessDialog
        open={linkDialogOpen}
        onClose={() => {
          if (!linkMinecraftMutation.isPending) {
            setLinkDialogOpen(false)
            setLinkError(null)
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

        {linkError ? (
          <p className="form-error" role="alert">
            {linkError}
          </p>
        ) : null}

        <form
          className="editor-form"
          onSubmit={(e) => void handleLinkMinecraftSubmit(e)}
        >
          <label className="editor-field">
            <span>Minecraft Java username</span>
            <input
              type="text"
              required
              autoComplete="off"
              placeholder="e.g. Spizl"
              value={linkUsername}
              onChange={(e) => setLinkUsername(e.target.value)}
            />
          </label>
          <div className="confirm-dialog-actions">
            <button
              className="secondary-button"
              type="button"
              disabled={linkMinecraftMutation.isPending}
              onClick={() => {
                setLinkDialogOpen(false)
                setLinkError(null)
              }}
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
        open={pendingDelete !== null}
        title={
          pendingDelete?.kind === 'story'
            ? 'Delete story?'
            : pendingDelete?.kind === 'event'
              ? 'Delete event?'
              : pendingDelete?.kind === 'screenshot'
                ? 'Delete screenshot?'
                : 'Withdraw application?'
        }
        description={
          pendingDelete?.kind === 'withdraw'
            ? `Withdraw your pending whitelist application for "${pendingDelete.minecraftUsername}"? You can submit a new application right away.`
            : pendingDelete
              ? `Permanently delete "${pendingDelete.title}"? This action cannot be undone.`
              : ''
        }
        confirmLabel={
          pendingDelete?.kind === 'withdraw'
            ? 'Withdraw application'
            : 'Delete permanently'
        }
        isPending={
          deleteStoryMutation.isPending ||
          deleteEventMutation.isPending ||
          deleteScreenshotMutation.isPending ||
          withdrawMutation.isPending
        }
        onConfirm={() => void handleConfirmDelete()}
        onClose={() => setPendingDelete(null)}
      />
    </>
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
        <p className="form-error" role="alert">
          Unable to load your application status right now.
        </p>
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
