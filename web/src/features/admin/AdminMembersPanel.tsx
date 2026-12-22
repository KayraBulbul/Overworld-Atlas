import { useState, type FormEvent } from 'react'
import { describeError } from '../../api/client'
import {
  FormError,
  FormFeedback,
  type Feedback,
} from '../../components/forms/FormFeedback'
import { TextField } from '../../components/forms/TextField'
import {
  roleLabels,
  type AdminUpdateMemberPayload,
  type AuthUser,
  type UserRole,
} from '../auth/authApi'
import {
  useAdminMembers,
  useCreateAdminMember,
  useUpdateAdminMember,
} from '../auth/useAuth'

export function AdminMembersPanel({ currentUser }: { currentUser: AuthUser }) {
  const adminQuery = useAdminMembers()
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
  const [feedback, setFeedback] = useState<Feedback | null>(null)

  const members = adminQuery.data?.members ?? []
  const players = adminQuery.data?.players ?? []

  async function submit(
    action: () => Promise<unknown>,
    success: string,
    fallback: string,
  ) {
    setFeedback(null)
    try {
      await action()
      setFeedback({ kind: 'success', message: success })
    } catch (error) {
      setFeedback({ kind: 'error', message: describeError(error, fallback) })
    }
  }

  function updateMember(
    member: AuthUser,
    payload: AdminUpdateMemberPayload,
    success: string,
    fallback: string,
  ) {
    return submit(
      () => updateMutation.mutateAsync({ userId: member.userId, payload }),
      success,
      fallback,
    )
  }

  function handleProvisionSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const isNew = linkMode === 'new'

    return submit(
      async () => {
        await createMutation.mutateAsync({
          discordId: discordId.trim(),
          discordUsername: discordUsername.trim() || undefined,
          role,
          playerId: (linkMode === 'existing' && selectedPlayerId) || undefined,
          minecraftUsername: (isNew && minecraftUsername.trim()) || undefined,
          minecraftId: (isNew && minecraftId.trim()) || undefined,
        })
        setDiscordId('')
        setDiscordUsername('')
        setSelectedPlayerId('')
        setMinecraftUsername('')
        setMinecraftId('')
      },
      'New member account added.',
      'Unable to create member account right now.',
    )
  }

  function handleInlineMinecraftLink(
    member: AuthUser,
    event: FormEvent<HTMLFormElement>,
  ) {
    event.preventDefault()

    return submit(
      async () => {
        await updateMutation.mutateAsync({
          userId: member.userId,
          payload: {
            minecraftUsername: inlineMcUsername.trim(),
            minecraftId: inlineMcUuid.trim() || undefined,
          },
        })
        setInlineLookup(null)
      },
      `Linked Minecraft player to ${member.discordUsername}.`,
      'Unable to link Minecraft player.',
    )
  }

  function setInlineLookup(memberId: string | null) {
    setLinkingMemberId(memberId)
    setInlineMcUsername('')
    setInlineMcUuid('')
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

      <FormFeedback feedback={feedback} />

      <form
        className="editor-form admin-provision-form"
        onSubmit={(e) => void handleProvisionSubmit(e)}
      >
        <div className="editor-field-grid">
          <TextField
            label="Discord user ID"
            inputMode="numeric"
            required
            placeholder="e.g. 123456789012345678"
            value={discordId}
            onValueChange={setDiscordId}
          />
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
          <TextField
            label="Discord handle (optional)"
            placeholder="Refreshed on first login"
            value={discordUsername}
            onValueChange={setDiscordUsername}
          />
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
              {players.map((p) => (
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
            <TextField
              label="Minecraft Java username"
              required
              placeholder="e.g. Spizl"
              value={minecraftUsername}
              onValueChange={setMinecraftUsername}
            />
            <TextField
              label="Manual Minecraft UUID (optional)"
              placeholder="Auto-resolved via Mojang if blank"
              value={minecraftId}
              onValueChange={setMinecraftId}
            />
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
        <FormError message="Unable to load member accounts." />
      ) : (
        <div className="admin-members-list">
          {members.map((member) => {
            const availablePlayers = players.filter(
              (p) => !p.linkedUserId || p.linkedUserId === member.userId,
            )
            const isSelf = member.userId === currentUser.userId
            const isLinking = member.userId === linkingMemberId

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
                      onChange={(e) => {
                        const nextRole = e.target.value as UserRole
                        void updateMember(
                          member,
                          { role: nextRole },
                          `Updated ${member.discordUsername} to ${roleLabels[nextRole]}.`,
                          'Unable to update member role.',
                        )
                      }}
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
                      onChange={(e) => {
                        const playerId = e.target.value
                        void updateMember(
                          member,
                          playerId ? { playerId } : { unlinkPlayer: true },
                          playerId
                            ? `Linked Minecraft player to ${member.discordUsername}.`
                            : `Unlinked Minecraft player from ${member.discordUsername}.`,
                          'Unable to update Minecraft player link.',
                        )
                      }}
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
                    onClick={() =>
                      setInlineLookup(isLinking ? null : member.userId)
                    }
                  >
                    {isLinking ? 'Close lookup' : 'Link by username'}
                  </button>
                </div>

                {isLinking ? (
                  <form
                    className="editor-form admin-inline-lookup"
                    onSubmit={(e) => void handleInlineMinecraftLink(member, e)}
                  >
                    <div className="editor-field-grid">
                      <TextField
                        label="Minecraft Java username"
                        required
                        placeholder="e.g. Spizl"
                        value={inlineMcUsername}
                        onValueChange={setInlineMcUsername}
                      />
                      <TextField
                        label="Manual UUID (optional)"
                        placeholder="Auto-resolved via Mojang if blank"
                        value={inlineMcUuid}
                        onValueChange={setInlineMcUuid}
                      />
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
