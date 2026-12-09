import { useState, type FormEvent } from 'react'
import { Link, useNavigate } from 'react-router-dom'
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
import {
  discordLoginUrl,
  type AdminPlayerOption,
  type AuthUser,
  type UserRole,
} from '../features/auth/authApi'
import { useAuth } from '../features/auth/authContext'
import {
  useAccountEvents,
  useAccountStories,
  useAdminMembers,
  useCreateAdminMember,
  useLinkMinecraftAccount,
  useLogout,
  useUnlinkMinecraftAccount,
  useUpdateAdminMember,
} from '../features/auth/useAuth'
import { useDeleteEvent } from '../features/events/useEvents'
import { PlayerHead } from '../features/server-status/PlayerHead'
import { useDeleteStory } from '../features/stories/useStories'
import { useTheme } from '../features/theme/themeContext'

const roleLabels: Record<UserRole, string> = {
  applicant: 'Applicant',
  member: 'Member',
  admin: 'Admin',
}

type PendingDelete =
  | { kind: 'story'; slug: string; title: string }
  | { kind: 'event'; slug: string; title: string }
  | null

export function AccountPage() {
  const navigate = useNavigate()
  const { user, isLoading } = useAuth()
  const { openJoinPreview } = useAccessPreview()
  const { theme, setTheme } = useTheme()
  const logoutMutation = useLogout()
  const linkMinecraftMutation = useLinkMinecraftAccount()
  const unlinkMinecraftMutation = useUnlinkMinecraftAccount()
  const deleteStoryMutation = useDeleteStory()
  const deleteEventMutation = useDeleteEvent()
  const [pendingDelete, setPendingDelete] = useState<PendingDelete>(null)
  const [linkDialogOpen, setLinkDialogOpen] = useState(false)
  const [linkUsername, setLinkUsername] = useState('')
  const [linkError, setLinkError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)

  const storiesQuery = useAccountStories(Boolean(user))
  const eventsQuery = useAccountEvents(Boolean(user))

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
      } else {
        await deleteEventMutation.mutateAsync(pendingDelete.slug)
      }
      setPendingDelete(null)
    } catch (error) {
      setActionError(
        error instanceof ApiError
          ? error.message
          : 'Unable to delete this entry right now.',
      )
    }
  }

  return (
    <>
      <PageMasthead
        title="Account & publishing"
        description="Manage your Discord identity, theme preference, field notes, and scheduled events."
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
                onClick={openJoinPreview}
              >
                Request Access (Join)
              </button>
            </div>
          </div>
        ) : (
          <div className="account-stack">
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
                        <div>
                          <strong>{user.player.username}</strong>
                          <span>Author &amp; organiser attribution</span>
                        </div>
                      </div>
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
                    </div>
                  ) : (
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
                  {user.role === 'applicant'
                    ? 'Publishing unlocks once your account is promoted to Member.'
                    : 'Link your Minecraft player profile to write and publish stories.'}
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
                    <article className="account-content-row" key={story.slug}>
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
                  {user.role === 'applicant'
                    ? 'Event scheduling unlocks once your account is promoted to Member.'
                    : 'Link your Minecraft player profile to schedule community events.'}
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
                    <article className="account-content-row" key={event.slug}>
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

            {user.role === 'admin' ? (
              <AdminMembersPanel currentUser={user} />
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
        closeLabel="Close link Minecraft dialog"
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
          pendingDelete?.kind === 'story' ? 'Delete story?' : 'Delete event?'
        }
        description={
          pendingDelete
            ? `Permanently delete "${pendingDelete.title}"? This action cannot be undone.`
            : ''
        }
        confirmLabel="Delete permanently"
        isPending={
          deleteStoryMutation.isPending || deleteEventMutation.isPending
        }
        onConfirm={() => void handleConfirmDelete()}
        onClose={() => setPendingDelete(null)}
      />
    </>
  )
}

function AdminMembersPanel({ currentUser }: { currentUser: AuthUser }) {
  const adminQuery = useAdminMembers(true)
  const createMutation = useCreateAdminMember()
  const updateMutation = useUpdateAdminMember()

  const [discordId, setDiscordId] = useState('')
  const [discordUsername, setDiscordUsername] = useState('')
  const [role, setRole] = useState<UserRole>('member')
  const [linkMode, setLinkMode] = useState<'existing' | 'new' | 'none'>(
    'existing',
  )
  const [selectedPlayerId, setSelectedPlayerId] = useState('')
  const [minecraftUsername, setMinecraftUsername] = useState('')
  const [minecraftId, setMinecraftId] = useState('')
  const [linkingMemberId, setLinkingMemberId] = useState<string | null>(null)
  const [inlineMcUsername, setInlineMcUsername] = useState('')
  const [inlineMcUuid, setInlineMcUuid] = useState('')
  const [feedback, setFeedback] = useState<{
    kind: 'error' | 'success'
    message: string
  } | null>(null)

  const members = adminQuery.data?.members ?? []
  const players = adminQuery.data?.players ?? []

  async function handleProvisionSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFeedback(null)

    try {
      await createMutation.mutateAsync({
        discordId: discordId.trim(),
        discordUsername: discordUsername.trim() || undefined,
        role,
        playerId:
          linkMode === 'existing' && selectedPlayerId
            ? selectedPlayerId
            : undefined,
        minecraftUsername:
          linkMode === 'new' && minecraftUsername.trim()
            ? minecraftUsername.trim()
            : undefined,
        minecraftId:
          linkMode === 'new' && minecraftId.trim()
            ? minecraftId.trim()
            : undefined,
      })

      setDiscordId('')
      setDiscordUsername('')
      setSelectedPlayerId('')
      setMinecraftUsername('')
      setMinecraftId('')
      setFeedback({
        kind: 'success',
        message: 'New member account added.',
      })
    } catch (error) {
      setFeedback({
        kind: 'error',
        message:
          error instanceof ApiError
            ? error.message
            : 'Unable to create member account right now.',
      })
    }
  }

  async function handleInlineMinecraftLink(
    member: AuthUser,
    event: FormEvent<HTMLFormElement>,
  ) {
    event.preventDefault()
    setFeedback(null)
    try {
      await updateMutation.mutateAsync({
        userId: member.userId,
        payload: {
          minecraftUsername: inlineMcUsername.trim(),
          minecraftId: inlineMcUuid.trim() || undefined,
        },
      })
      setLinkingMemberId(null)
      setInlineMcUsername('')
      setInlineMcUuid('')
      setFeedback({
        kind: 'success',
        message: `Linked Minecraft player to ${member.discordUsername}.`,
      })
    } catch (error) {
      setFeedback({
        kind: 'error',
        message:
          error instanceof ApiError
            ? error.message
            : 'Unable to link Minecraft player.',
      })
    }
  }

  async function handleQuickRoleChange(member: AuthUser, nextRole: UserRole) {
    setFeedback(null)
    try {
      await updateMutation.mutateAsync({
        userId: member.userId,
        payload: { role: nextRole },
      })
      setFeedback({
        kind: 'success',
        message: `Updated ${member.discordUsername} to ${roleLabels[nextRole]}.`,
      })
    } catch (error) {
      setFeedback({
        kind: 'error',
        message:
          error instanceof ApiError
            ? error.message
            : 'Unable to update member role.',
      })
    }
  }

  async function handlePlayerAssignment(
    member: AuthUser,
    nextPlayerId: string,
  ) {
    setFeedback(null)
    try {
      await updateMutation.mutateAsync({
        userId: member.userId,
        payload:
          nextPlayerId === ''
            ? { unlinkPlayer: true }
            : { playerId: nextPlayerId },
      })
      setFeedback({
        kind: 'success',
        message:
          nextPlayerId === ''
            ? `Unlinked Minecraft player from ${member.discordUsername}.`
            : `Linked Minecraft player to ${member.discordUsername}.`,
      })
    } catch (error) {
      setFeedback({
        kind: 'error',
        message:
          error instanceof ApiError
            ? error.message
            : 'Unable to update Minecraft player link.',
      })
    }
  }

  return (
    <section
      className="account-card admin-members-card"
      aria-labelledby="admin-members-heading"
    >
      <div className="account-section-header">
        <div>
          <p className="eyebrow">Admin tools</p>
          <h2 id="admin-members-heading">Members &amp; Minecraft links</h2>
        </div>
      </div>
      <p className="account-subtext">
        Add new server members by Discord ID below (existing accounts are edited
        directly in the member list). New Minecraft usernames resolve their UUID
        automatically via Mojang (with an optional manual UUID override).
      </p>

      {feedback ? (
        <p
          className={
            feedback.kind === 'error' ? 'form-error' : 'form-success-note'
          }
          role={feedback.kind === 'error' ? 'alert' : 'status'}
        >
          {feedback.message}
        </p>
      ) : null}

      <form
        className="editor-form admin-provision-form"
        onSubmit={(e) => void handleProvisionSubmit(e)}
      >
        <div className="editor-field-grid">
          <label className="editor-field">
            <span>Discord user ID</span>
            <input
              type="text"
              inputMode="numeric"
              required
              placeholder="e.g. 123456789012345678"
              value={discordId}
              onChange={(e) => setDiscordId(e.target.value)}
            />
          </label>
          <label className="editor-field">
            <span>Role</span>
            <select
              value={role}
              onChange={(e) => setRole(e.target.value as UserRole)}
            >
              <option value="member">Member</option>
              <option value="admin">Admin</option>
              <option value="applicant">Applicant</option>
            </select>
          </label>
          <label className="editor-field">
            <span>Discord handle (optional)</span>
            <input
              type="text"
              placeholder="Refreshed on first login"
              value={discordUsername}
              onChange={(e) => setDiscordUsername(e.target.value)}
            />
          </label>
          <label className="editor-field">
            <span>Minecraft player link</span>
            <select
              value={linkMode}
              onChange={(e) =>
                setLinkMode(e.target.value as 'existing' | 'new' | 'none')
              }
            >
              <option value="existing">Link existing player</option>
              <option value="new">Look up / create player by username</option>
              <option value="none">Leave unlinked for now</option>
            </select>
          </label>
        </div>

        {linkMode === 'existing' ? (
          <label className="editor-field">
            <span>Existing player</span>
            <select
              value={selectedPlayerId}
              onChange={(e) => setSelectedPlayerId(e.target.value)}
            >
              <option value="">Select a player...</option>
              {players.map((p: AdminPlayerOption) => (
                <option key={p.playerId} value={p.playerId}>
                  {p.username}
                  {p.linkedUserId ? ' (already linked)' : ''}
                </option>
              ))}
            </select>
          </label>
        ) : null}

        {linkMode === 'new' ? (
          <div className="editor-field-grid">
            <label className="editor-field">
              <span>Minecraft Java username</span>
              <input
                type="text"
                required
                placeholder="e.g. Spizl"
                value={minecraftUsername}
                onChange={(e) => setMinecraftUsername(e.target.value)}
              />
            </label>
            <label className="editor-field">
              <span>Manual Minecraft UUID (optional)</span>
              <input
                type="text"
                placeholder="Auto-resolved via Mojang if blank"
                value={minecraftId}
                onChange={(e) => setMinecraftId(e.target.value)}
              />
            </label>
          </div>
        ) : null}

        <div className="editor-actions">
          <button
            className="primary-button"
            type="submit"
            disabled={createMutation.isPending}
          >
            {createMutation.isPending ? 'Adding member...' : 'Add new member'}
          </button>
        </div>
      </form>

      {adminQuery.isPending ? (
        <p className="account-subtext">Loading community accounts...</p>
      ) : adminQuery.isError ? (
        <p className="form-error" role="alert">
          Unable to load member accounts.
        </p>
      ) : (
        <div className="admin-members-list">
          {members.map((member) => {
            const availablePlayers = players.filter(
              (p) => !p.linkedUserId || p.linkedUserId === member.userId,
            )
            const isSelf = member.userId === currentUser.userId

            return (
              <div className="admin-member-row" key={member.userId}>
                <div className="admin-member-info">
                  <strong>
                    {member.discordGlobalName ?? member.discordUsername}
                    {isSelf ? ' (You)' : ''}
                  </strong>
                  <span className="account-subtext">
                    @{member.discordUsername} · ID {member.discordId}
                  </span>
                </div>

                <div className="admin-member-controls">
                  <label className="admin-inline-control">
                    <span>Role</span>
                    <select
                      aria-label={`Role for ${member.discordUsername}`}
                      value={member.role}
                      disabled={updateMutation.isPending}
                      onChange={(e) =>
                        void handleQuickRoleChange(
                          member,
                          e.target.value as UserRole,
                        )
                      }
                    >
                      <option value="admin">Admin</option>
                      <option value="member" disabled={isSelf}>
                        Member
                      </option>
                      <option value="applicant" disabled={isSelf}>
                        Applicant
                      </option>
                    </select>
                  </label>

                  <label className="admin-inline-control">
                    <span>Player</span>
                    <select
                      aria-label={`Minecraft player for ${member.discordUsername}`}
                      value={member.player?.playerId ?? ''}
                      disabled={updateMutation.isPending}
                      onChange={(e) =>
                        void handlePlayerAssignment(member, e.target.value)
                      }
                    >
                      <option value="">Unlinked</option>
                      {availablePlayers.map((p) => (
                        <option key={p.playerId} value={p.playerId}>
                          {p.username}
                        </option>
                      ))}
                    </select>
                  </label>

                  <button
                    className="secondary-button"
                    type="button"
                    onClick={() => {
                      if (linkingMemberId === member.userId) {
                        setLinkingMemberId(null)
                      } else {
                        setLinkingMemberId(member.userId)
                        setInlineMcUsername('')
                        setInlineMcUuid('')
                      }
                    }}
                  >
                    {linkingMemberId === member.userId
                      ? 'Close lookup'
                      : 'Link by username'}
                  </button>
                </div>

                {linkingMemberId === member.userId ? (
                  <form
                    className="editor-form admin-inline-lookup"
                    onSubmit={(e) => void handleInlineMinecraftLink(member, e)}
                  >
                    <div className="editor-field-grid">
                      <label className="editor-field">
                        <span>Minecraft Java username</span>
                        <input
                          type="text"
                          required
                          placeholder="e.g. Spizl"
                          value={inlineMcUsername}
                          onChange={(e) => setInlineMcUsername(e.target.value)}
                        />
                      </label>
                      <label className="editor-field">
                        <span>Manual UUID (optional)</span>
                        <input
                          type="text"
                          placeholder="Auto-resolved via Mojang if blank"
                          value={inlineMcUuid}
                          onChange={(e) => setInlineMcUuid(e.target.value)}
                        />
                      </label>
                    </div>
                    <div className="editor-actions">
                      <button
                        className="primary-button"
                        type="submit"
                        disabled={updateMutation.isPending}
                      >
                        {updateMutation.isPending
                          ? 'Linking...'
                          : 'Look up & link player'}
                      </button>
                    </div>
                  </form>
                ) : null}
              </div>
            )
          })}
        </div>
      )}
    </section>
  )
}
