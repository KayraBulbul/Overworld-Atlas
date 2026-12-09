import { useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import type { AdminPlayerOption, AuthUser, UserRole } from '../auth/authApi'
import {
  useAdminMembers,
  useCreateAdminMember,
  useUpdateAdminMember,
} from '../auth/useAuth'

const roleLabels: Record<UserRole, string> = {
  applicant: 'Applicant',
  member: 'Member',
  admin: 'Admin',
}

export function AdminMembersPanel({ currentUser }: { currentUser: AuthUser }) {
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
          <p className="eyebrow">Community roster</p>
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
