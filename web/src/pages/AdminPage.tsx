import { useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { describeError } from '../api/client'
import { formatStoryDate } from '../api/dateTime'
import { AccountGate } from '../components/content/AccountGate'
import { ConfirmDialog } from '../components/content/ConfirmDialog'
import { ContentState } from '../components/content/ContentState'
import { PageMasthead } from '../components/content/PageMasthead'
import {
  FormError,
  FormFeedback,
  type Feedback,
} from '../components/forms/FormFeedback'
import { TextField } from '../components/forms/TextField'
import { ToggleButton } from '../components/forms/ToggleButton'
import { useCopyToClipboard } from '../components/server/useCopyToClipboard'
import { AdminMembersPanel } from '../features/admin/AdminMembersPanel'
import type {
  AdminApplication,
  AdminApplicationStatusFilter,
} from '../features/applications/applicationsApi'
import {
  useAdminApplications,
  useApproveAdminApplication,
  useDenyAdminApplication,
} from '../features/applications/useApplications'
import { discordLoginUrl } from '../features/auth/authApi'
import { useAuth } from '../features/auth/authContext'
import { PlayerHead } from '../features/server-status/PlayerHead'

type AdminSection = 'applications' | 'members'

const statusLabels: Record<AdminApplicationStatusFilter, string> = {
  pending: 'Pending',
  approved: 'Approved',
  denied: 'Denied',
  withdrawn: 'Withdrawn',
  all: 'All',
}

const statusFilters = Object.keys(
  statusLabels,
) as AdminApplicationStatusFilter[]

export function AdminPage() {
  const { user, isLoading } = useAuth()
  const [searchParams, setSearchParams] = useSearchParams()

  const rawTab = searchParams.get('tab')
  const activeSection: AdminSection =
    rawTab === 'members' ? 'members' : 'applications'

  const rawStatus = searchParams.get('status')
  const statusFilter =
    statusFilters.find((status) => status === rawStatus) ?? 'pending'

  const isAdmin = user?.role === 'admin'
  const applicationsQuery = useAdminApplications(statusFilter, isAdmin)
  const pendingCount = applicationsQuery.data?.pendingCount ?? 0

  function setSection(section: AdminSection) {
    const next = new URLSearchParams(searchParams)
    if (section === 'applications') {
      next.delete('tab')
    } else {
      next.set('tab', section)
    }
    setSearchParams(next, { replace: true })
  }

  function setStatus(status: AdminApplicationStatusFilter) {
    const next = new URLSearchParams(searchParams)
    if (status === 'pending') {
      next.delete('status')
    } else {
      next.set('status', status)
    }
    setSearchParams(next, { replace: true })
  }

  return (
    <>
      <PageMasthead
        title="Admin queue"
        description="Review whitelist applications, copy server whitelist commands, and manage community member links."
      />

      <section className="page-shell page-content" aria-label="Admin workspace">
        {isLoading ? (
          <ContentState
            kind="loading"
            title="Checking admin access"
            message="Verifying your Overworld Atlas permissions."
          />
        ) : !user ? (
          <AccountGate
            eyebrow="Admin sign-in"
            title="Sign in with an admin Discord account"
            message="The application queue and member controls are restricted to server administrators."
          >
            <a
              className="discord-login-button"
              href={discordLoginUrl('/admin')}
            >
              Log In with Discord
            </a>
          </AccountGate>
        ) : !isAdmin ? (
          <AccountGate
            eyebrow="Access restricted"
            title="Admin permissions required"
            message="Your account does not have administrator permissions to view the whitelist queue."
          >
            <Link className="primary-button" to="/account">
              Back to Account
            </Link>
          </AccountGate>
        ) : (
          <div className="account-stack">
            <div
              className="admin-tab-bar"
              role="group"
              aria-label="Admin sections"
            >
              <ToggleButton
                pressed={activeSection === 'applications'}
                onClick={() => setSection('applications')}
              >
                Applications queue
                {pendingCount > 0 ? ` (${pendingCount})` : ''}
              </ToggleButton>
              <ToggleButton
                pressed={activeSection === 'members'}
                onClick={() => setSection('members')}
              >
                Members &amp; Minecraft links
              </ToggleButton>
            </div>

            {activeSection === 'applications' ? (
              <AdminApplicationsQueue
                statusFilter={statusFilter}
                onStatusChange={setStatus}
                applications={applicationsQuery.data?.applications ?? []}
                pendingCount={pendingCount}
                isPending={applicationsQuery.isPending}
                isError={applicationsQuery.isError}
              />
            ) : (
              <AdminMembersPanel currentUser={user} />
            )}
          </div>
        )}
      </section>
    </>
  )
}

function AdminApplicationsQueue({
  statusFilter,
  onStatusChange,
  applications,
  pendingCount,
  isPending,
  isError,
}: {
  statusFilter: AdminApplicationStatusFilter
  onStatusChange: (status: AdminApplicationStatusFilter) => void
  applications: AdminApplication[]
  pendingCount: number
  isPending: boolean
  isError: boolean
}) {
  const [feedback, setFeedback] = useState<Feedback | null>(null)

  return (
    <section
      className="account-card"
      aria-labelledby="admin-applications-heading"
    >
      <div className="account-section-header">
        <div>
          <p className="eyebrow">Manual whitelist workflow</p>
          <h2 id="admin-applications-heading">Whitelist applications</h2>
        </div>
        <div
          className="admin-filter-group"
          role="group"
          aria-label="Filter applications by status"
        >
          {statusFilters.map((status) => (
            <ToggleButton
              key={status}
              pressed={statusFilter === status}
              onClick={() => onStatusChange(status)}
            >
              {statusLabels[status]}
              {status === 'pending' && pendingCount > 0
                ? ` (${pendingCount})`
                : ''}
            </ToggleButton>
          ))}
        </div>
      </div>

      <p className="account-subtext">
        Run the copied <code>/whitelist add</code> command in your Minecraft
        server console, then approve the application to promote the player to
        Member, link their Minecraft profile, and welcome them on Discord.
      </p>

      <FormFeedback feedback={feedback} />

      {isPending ? (
        <p className="account-subtext">Loading applications...</p>
      ) : isError ? (
        <FormError message="Unable to load whitelist applications right now." />
      ) : applications.length === 0 ? (
        <p className="account-subtext admin-empty-note">
          {statusFilter === 'pending'
            ? 'No pending applications right now.'
            : `No ${statusFilter === 'all' ? '' : `${statusFilter} `}applications found.`}
        </p>
      ) : (
        <div className="admin-applications-list">
          {applications.map((app) => (
            <AdminApplicationCard
              key={app.applicationId}
              application={app}
              onFeedback={setFeedback}
            />
          ))}
        </div>
      )}
    </section>
  )
}

function AdminApplicationCard({
  application,
  onFeedback,
}: {
  application: AdminApplication
  onFeedback: (feedback: Feedback | null) => void
}) {
  const approveMutation = useApproveAdminApplication()
  const denyMutation = useDenyAdminApplication()

  const { copyState, copy } = useCopyToClipboard(2000)
  const [showReviewForm, setShowReviewForm] = useState(false)
  const [denyConfirmOpen, setDenyConfirmOpen] = useState(false)
  const [overrideUsername, setOverrideUsername] = useState(
    application.minecraftUsername,
  )
  const [decisionReason, setDecisionReason] = useState('')
  const [adminNote, setAdminNote] = useState('')
  const [manualMinecraftId, setManualMinecraftId] = useState('')
  const [cardError, setCardError] = useState<string | null>(null)

  const effectiveUsername =
    overrideUsername.trim() || application.minecraftUsername
  const whitelistCommand = `/whitelist add ${effectiveUsername}`
  const isBusy = approveMutation.isPending || denyMutation.isPending
  const applicantDisplayName =
    application.applicant.discordGlobalName ??
    application.applicant.discordUsername

  async function handleApprove() {
    setCardError(null)
    onFeedback(null)
    const trimmedOverride = overrideUsername.trim()
    const usernameChanged =
      trimmedOverride !== '' &&
      trimmedOverride.toLowerCase() !==
        application.minecraftUsername.toLowerCase()

    try {
      await approveMutation.mutateAsync({
        applicationId: application.applicationId,
        payload: {
          minecraftUsername: usernameChanged ? trimmedOverride : undefined,
          minecraftId: manualMinecraftId.trim() || undefined,
          decisionReason: decisionReason.trim() || undefined,
          adminNote: adminNote.trim() || undefined,
        },
      })
      onFeedback({
        kind: 'success',
        message: `Approved ${effectiveUsername} (@${application.applicant.discordUsername}) and promoted them to Member.`,
      })
    } catch (error) {
      setCardError(
        describeError(error, 'Unable to approve this application right now.'),
      )
    }
  }

  async function handleConfirmDeny() {
    setCardError(null)
    onFeedback(null)
    try {
      await denyMutation.mutateAsync({
        applicationId: application.applicationId,
        payload: {
          decisionReason: decisionReason.trim() || undefined,
          adminNote: adminNote.trim() || undefined,
        },
      })
      setDenyConfirmOpen(false)
      onFeedback({
        kind: 'success',
        message: `Denied application for ${application.minecraftUsername} (@${application.applicant.discordUsername}).`,
      })
    } catch (error) {
      setDenyConfirmOpen(false)
      setCardError(
        describeError(error, 'Unable to deny this application right now.'),
      )
    }
  }

  const trimmedReason = decisionReason.trim()

  return (
    <article className="admin-application-card">
      <div className="admin-application-header">
        <div className="admin-application-identity">
          {application.applicant.discordAvatarUrl ? (
            <img
              className="discord-avatar admin-application-avatar"
              src={application.applicant.discordAvatarUrl}
              alt={`${applicantDisplayName} Discord avatar`}
              width={44}
              height={44}
            />
          ) : (
            <span
              className="discord-avatar discord-avatar-fallback admin-application-avatar"
              aria-hidden="true"
            >
              {applicantDisplayName.slice(0, 1).toUpperCase()}
            </span>
          )}
          <div>
            <h3>{applicantDisplayName}</h3>
            <p className="account-subtext">
              @{application.applicant.discordUsername} · Discord ID{' '}
              {application.applicant.discordId}
            </p>
          </div>
        </div>

        <div className="account-row-badges">
          <span
            className="application-status-badge"
            data-status={application.status}
          >
            {statusLabels[application.status]}
          </span>
          <span className="account-row-date">
            Applied {formatStoryDate(application.createdAt)}
          </span>
        </div>
      </div>

      <div className="admin-application-minecraft">
        <div className="account-linked-player">
          {application.minecraftUuid ? (
            <PlayerHead uuid={application.minecraftUuid} />
          ) : null}
          <div>
            <strong>{application.minecraftUsername}</strong>
            <span className="account-subtext admin-mc-meta">
              {application.minecraftUuid
                ? `UUID ${application.minecraftUuid}`
                : 'Mojang UUID pending (will look up on approval)'}
            </span>
          </div>
        </div>

        {application.status === 'pending' ? (
          <div className="whitelist-command-box">
            <code>{whitelistCommand}</code>
            <button
              className="secondary-button"
              type="button"
              onClick={() => void copy(whitelistCommand)}
            >
              {copyState === 'copied'
                ? 'Copied'
                : copyState === 'failed'
                  ? 'Copy failed'
                  : 'Copy command'}
            </button>
          </div>
        ) : null}
      </div>

      <p className="admin-application-intro">{application.introduction}</p>

      {application.status !== 'pending' ? (
        <div className="admin-application-review-meta">
          {application.reviewedAt ? (
            <p className="account-subtext">
              Reviewed {formatStoryDate(application.reviewedAt)}
              {application.reviewer
                ? ` by ${application.reviewer.discordGlobalName ?? application.reviewer.discordUsername}`
                : ''}
            </p>
          ) : null}
          {application.decisionReason ? (
            <p className="admin-note-line">
              <strong>Applicant reason:</strong> {application.decisionReason}
            </p>
          ) : null}
          {application.adminNote ? (
            <p className="admin-note-line">
              <strong>Private admin note:</strong> {application.adminNote}
            </p>
          ) : null}
        </div>
      ) : (
        <div className="admin-application-actions-block">
          <FormError message={cardError} />

          {showReviewForm || !application.minecraftUuid ? (
            <div className="admin-review-notes-grid">
              <TextField
                label="Applicant-visible reason (optional, shown on denial)"
                maxLength={500}
                placeholder="e.g. Please mention who invited you"
                value={decisionReason}
                onValueChange={setDecisionReason}
                disabled={isBusy}
              />
              <TextField
                label="Private admin note (optional, admins only)"
                maxLength={1000}
                placeholder="Internal context for admins"
                value={adminNote}
                onValueChange={setAdminNote}
                disabled={isBusy}
              />
              <TextField
                label="Minecraft username override (optional)"
                maxLength={16}
                placeholder={application.minecraftUsername}
                value={overrideUsername}
                onValueChange={setOverrideUsername}
                disabled={isBusy}
              />
              {!application.minecraftUuid ? (
                <TextField
                  label="Manual Minecraft UUID override (optional)"
                  placeholder="Auto-resolved via Mojang on approve if blank"
                  value={manualMinecraftId}
                  onValueChange={setManualMinecraftId}
                  disabled={isBusy}
                />
              ) : null}
            </div>
          ) : null}

          <div className="admin-application-actions">
            <button
              className="primary-button"
              type="button"
              disabled={isBusy}
              onClick={() => void handleApprove()}
            >
              {approveMutation.isPending ? 'Approving...' : 'Approve & link'}
            </button>
            <button
              className="danger-button"
              type="button"
              disabled={isBusy}
              onClick={() => setDenyConfirmOpen(true)}
            >
              {denyMutation.isPending ? 'Denying...' : 'Deny'}
            </button>
            {application.minecraftUuid ? (
              <button
                className="secondary-button"
                type="button"
                disabled={isBusy}
                onClick={() => setShowReviewForm((open) => !open)}
              >
                {showReviewForm ? 'Hide notes' : 'Add reason / note'}
              </button>
            ) : null}
          </div>
        </div>
      )}

      <ConfirmDialog
        open={denyConfirmOpen}
        title={`Deny ${application.minecraftUsername}'s application?`}
        description={`Deny @${application.applicant.discordUsername} (${application.minecraftUsername})${trimmedReason ? ` with reason: "${trimmedReason}"` : ''}? They will be able to submit a new application later.`}
        confirmLabel="Deny application"
        isPending={denyMutation.isPending}
        onConfirm={() => void handleConfirmDeny()}
        onClose={() => setDenyConfirmOpen(false)}
      />
    </article>
  )
}
