import { useState, type FormEvent } from 'react'
import { ApiError } from '../../api/client'
import { formatStoryDate } from '../../api/dateTime'
import { applicationNavigation } from '../applications/applicationsApi'
import {
  useAccountApplications,
  useStartApplication,
  useSubmitApplication,
  useWithdrawApplication,
} from '../applications/useApplications'
import { useAuth } from '../auth/authContext'
import { AccessDialog } from './AccessDialog'

const MIN_INTRO_LENGTH = 10
const MAX_INTRO_LENGTH = 1000
const MAX_INTRO_BYTES = 2048
const MINECRAFT_USERNAME_RE = /^[A-Za-z0-9_]{3,16}$/

type JoinApplicationDialogProps = {
  open: boolean
  notice?: string | null
  onSwitchToLogin?: () => void
  onOpenChange: (open: boolean) => void
}

function describeJoinNotice(code: string): {
  kind: 'info' | 'error'
  title: string
  body: string
} {
  switch (code) {
    case 'no_account':
      return {
        kind: 'info',
        title: 'No community account found for that Discord user',
        body: 'Fill in your Minecraft Java username and a brief introduction below, then submit to connect Discord and request whitelist access.',
      }
    case 'cancelled':
      return {
        kind: 'info',
        title: 'Discord authorization cancelled',
        body: 'Your application was not submitted. You can finish connecting Discord whenever you are ready.',
      }
    case 'invalid_state':
      return {
        kind: 'error',
        title: 'Application session expired',
        body: 'Your Discord sign-in state expired or did not match. Please submit your application again.',
      }
    case 'discord_failed':
      return {
        kind: 'error',
        title: 'Unable to reach Discord',
        body: 'We could not verify your Discord account right now. Please try submitting again in a moment.',
      }
    default:
      return {
        kind: 'error',
        title: 'Unable to complete your application',
        body: 'Something went wrong while submitting your request. Please try again.',
      }
  }
}

export function JoinApplicationDialog({
  open,
  notice,
  onSwitchToLogin,
  onOpenChange,
}: JoinApplicationDialogProps) {
  return (
    <AccessDialog
      open={open}
      onClose={() => onOpenChange(false)}
      className="join-dialog"
      closeLabel="Close application"
      titleId="join-dialog-title"
    >
      {open ? (
        <JoinApplicationDialogBody
          notice={notice}
          onSwitchToLogin={onSwitchToLogin}
          onClose={() => onOpenChange(false)}
        />
      ) : null}
    </AccessDialog>
  )
}

function JoinApplicationDialogBody({
  notice,
  onSwitchToLogin,
  onClose,
}: {
  notice?: string | null
  onSwitchToLogin?: () => void
  onClose: () => void
}) {
  const { user } = useAuth()
  const isMemberOrAdmin = user?.role === 'member' || user?.role === 'admin'
  const isApplicant = user?.role === 'applicant'

  const myApplicationsQuery = useAccountApplications(Boolean(isApplicant))
  const startMutation = useStartApplication()
  const submitMutation = useSubmitApplication()
  const withdrawMutation = useWithdrawApplication()

  const [minecraftUsername, setMinecraftUsername] = useState('')
  const [introduction, setIntroduction] = useState('')
  const [rulesAccepted, setRulesAccepted] = useState(false)
  const [formError, setFormError] = useState<string | null>(null)
  const [submittedSuccess, setSubmittedSuccess] = useState(false)

  const latestApplication = myApplicationsQuery.data?.latest ?? null
  const hasPendingApplication = latestApplication?.status === 'pending'
  const noticeBanner = notice ? describeJoinNotice(notice) : null
  const isSubmitting = startMutation.isPending || submitMutation.isPending
  const introLength = introduction.trim().length

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFormError(null)

    const trimmedUsername = minecraftUsername.trim()
    const trimmedIntro = introduction.trim()

    if (!MINECRAFT_USERNAME_RE.test(trimmedUsername)) {
      setFormError(
        'Minecraft username must be 3-16 letters, numbers, or underscores.',
      )
      return
    }
    if (trimmedIntro.length < MIN_INTRO_LENGTH) {
      setFormError(
        `Please write a short introduction (at least ${MIN_INTRO_LENGTH} characters).`,
      )
      return
    }
    if (trimmedIntro.length > MAX_INTRO_LENGTH) {
      setFormError(
        `Introduction must be ${MAX_INTRO_LENGTH} characters or fewer.`,
      )
      return
    }
    if (new TextEncoder().encode(trimmedIntro).length > MAX_INTRO_BYTES) {
      setFormError(
        'Introduction exceeds the maximum size (2048 bytes). Please shorten it slightly.',
      )
      return
    }
    if (!rulesAccepted) {
      setFormError('You must agree to follow the server rules before applying.')
      return
    }

    const payload = {
      minecraftUsername: trimmedUsername,
      introduction: trimmedIntro,
      rulesAccepted: true,
    }

    try {
      if (isApplicant) {
        await submitMutation.mutateAsync(payload)
        setMinecraftUsername('')
        setIntroduction('')
        setRulesAccepted(false)
        setSubmittedSuccess(true)
        return
      }

      const { authorizeUrl } = await startMutation.mutateAsync(payload)
      applicationNavigation.redirectTo(authorizeUrl)
    } catch (error) {
      setFormError(
        error instanceof ApiError
          ? error.message
          : 'Unable to submit your application right now. Please try again.',
      )
    }
  }

  async function handleWithdrawPending() {
    if (!latestApplication) {
      return
    }
    setFormError(null)
    try {
      await withdrawMutation.mutateAsync(latestApplication.applicationId)
    } catch (error) {
      setFormError(
        error instanceof ApiError
          ? error.message
          : 'Unable to withdraw your application right now.',
      )
    }
  }

  return (
    <>
      <div className="dialog-heading">
        <h2 id="join-dialog-title">Request passage</h2>
      </div>

      <div className="join-details" aria-label="Application details">
        <div>
          <span>Review</span>
          <strong>Manual</strong>
        </div>
        <div>
          <span>Version</span>
          <strong>26.3</strong>
        </div>
        <div>
          <span>Client</span>
          <strong>Vanilla</strong>
        </div>
      </div>

      {isMemberOrAdmin ? (
        <div className="application-status-box">
          <p className="eyebrow">Already approved</p>
          <p>
            You are signed in as{' '}
            <strong>{user.discordGlobalName ?? user.discordUsername}</strong>{' '}
            and already have community access.
          </p>
          <div className="application-actions">
            <a className="primary-button" href="/account" onClick={onClose}>
              Go to Account
            </a>
          </div>
        </div>
      ) : submittedSuccess ? (
        <div className="application-status-box" role="status">
          <p className="eyebrow">Application received</p>
          <p>
            Your whitelist application is now pending admin review. You can
            track its status anytime on your account page.
          </p>
          <div className="application-actions">
            <a className="primary-button" href="/account" onClick={onClose}>
              View application status
            </a>
            <button
              className="secondary-button"
              type="button"
              onClick={onClose}
            >
              Close
            </button>
          </div>
        </div>
      ) : isApplicant && myApplicationsQuery.isPending ? (
        <p className="account-subtext">Checking your application status...</p>
      ) : isApplicant && hasPendingApplication && latestApplication ? (
        <div className="application-status-box">
          <p className="eyebrow">Pending review</p>
          <p>
            Your application for{' '}
            <strong>{latestApplication.minecraftUsername}</strong> (submitted{' '}
            {formatStoryDate(latestApplication.createdAt)}) is waiting for an
            admin to review it.
          </p>
          {formError ? (
            <p className="form-error" role="alert">
              {formError}
            </p>
          ) : null}
          <div className="application-actions">
            <a className="primary-button" href="/account" onClick={onClose}>
              View on Account
            </a>
            <button
              className="secondary-button"
              type="button"
              disabled={withdrawMutation.isPending}
              onClick={() => void handleWithdrawPending()}
            >
              {withdrawMutation.isPending
                ? 'Withdrawing...'
                : 'Withdraw application'}
            </button>
          </div>
        </div>
      ) : (
        <>
          {noticeBanner ? (
            <div
              className={
                noticeBanner.kind === 'error'
                  ? 'auth-error-notice'
                  : 'application-info-notice'
              }
              role={noticeBanner.kind === 'error' ? 'alert' : 'status'}
            >
              <strong>{noticeBanner.title}</strong>
              <p>{noticeBanner.body}</p>
            </div>
          ) : null}

          <form
            className="application-preview-form"
            onSubmit={(event) => void handleSubmit(event)}
          >
            <label htmlFor="minecraft-username">
              Minecraft Java username
              <input
                id="minecraft-username"
                name="minecraftUsername"
                autoComplete="off"
                required
                minLength={3}
                maxLength={16}
                placeholder="Your in-game name"
                value={minecraftUsername}
                onChange={(e) => setMinecraftUsername(e.target.value)}
                disabled={isSubmitting}
              />
            </label>

            <label htmlFor="introduction">
              <span className="field-label-row">
                <span>Introduction or connection to the group</span>
                <span className="field-char-count">
                  {introLength}/{MAX_INTRO_LENGTH}
                </span>
              </span>
              <textarea
                id="introduction"
                name="introduction"
                rows={4}
                required
                minLength={MIN_INTRO_LENGTH}
                maxLength={MAX_INTRO_LENGTH}
                placeholder="Tell us who you know on the server or what you enjoy building"
                value={introduction}
                onChange={(e) => setIntroduction(e.target.value)}
                disabled={isSubmitting}
              />
            </label>

            <label className="rules-agreement" htmlFor="rules-agreement">
              <input
                id="rules-agreement"
                name="rulesAgreement"
                type="checkbox"
                checked={rulesAccepted}
                onChange={(e) => setRulesAccepted(e.target.checked)}
                disabled={isSubmitting}
              />
              <span>
                I agree to respect fellow players, avoid griefing or cheating,
                and follow the server rules.
              </span>
            </label>

            {formError ? (
              <p className="form-error" role="alert">
                {formError}
              </p>
            ) : null}

            <div className="application-actions">
              <button
                className={
                  isApplicant ? 'primary-button' : 'discord-login-button'
                }
                type="submit"
                disabled={isSubmitting}
              >
                {isSubmitting
                  ? isApplicant
                    ? 'Submitting application...'
                    : 'Connecting to Discord...'
                  : isApplicant
                    ? 'Submit application'
                    : 'Continue with Discord & submit'}
              </button>
            </div>

            {!isApplicant && onSwitchToLogin ? (
              <p className="application-disabled-note" role="note">
                Already a whitelisted member?{' '}
                <button
                  className="inline-text-button"
                  type="button"
                  onClick={onSwitchToLogin}
                >
                  Log in with Discord instead
                </button>
                .
              </p>
            ) : null}
          </form>
        </>
      )}
    </>
  )
}
