import { discordLoginUrl } from '../auth/authApi'
import { AccessDialog } from './AccessDialog'

type LoginPreviewDialogProps = {
  open: boolean
  authError?: string | null
  nextPath?: string
  onSwitchToJoin?: () => void
  onOpenChange: (open: boolean) => void
}

function describeAuthError(code: string): {
  title: string
  body: string
  suggestJoin: boolean
} {
  switch (code) {
    case 'no_account':
      return {
        title: 'No community account found for that Discord user',
        body: 'Normal Discord login only signs in existing Overworld Atlas members. If you have not joined the server yet, choose Join to request access (or ask an admin to link your existing player account).',
        suggestJoin: true,
      }
    case 'cancelled':
      return {
        title: 'Discord sign-in cancelled',
        body: 'You cancelled authorization on Discord. Nothing was changed and no session was created.',
        suggestJoin: false,
      }
    case 'invalid_state':
      return {
        title: 'Sign-in session expired',
        body: 'Your Discord sign-in state expired or did not match. Please try logging in again.',
        suggestJoin: false,
      }
    case 'not_configured':
      return {
        title: 'Discord login is not configured yet',
        body: 'This environment does not have Discord OAuth credentials configured.',
        suggestJoin: false,
      }
    default:
      return {
        title: 'Unable to complete Discord login',
        body: 'We could not verify your Discord account right now. Please try again in a moment.',
        suggestJoin: false,
      }
  }
}

export function LoginPreviewDialog({
  open,
  authError,
  nextPath = '/account',
  onSwitchToJoin,
  onOpenChange,
}: LoginPreviewDialogProps) {
  const errorNotice = authError ? describeAuthError(authError) : null

  return (
    <AccessDialog
      open={open}
      onClose={() => onOpenChange(false)}
      className="login-dialog"
      closeLabel="Close login dialog"
      titleId="login-dialog-title"
      descriptionId="login-dialog-description"
    >
      <p className="eyebrow">Member access</p>
      <h2 id="login-dialog-title">Log in as a returning member</h2>
      <p className="dialog-description" id="login-dialog-description">
        Normal Discord login restores an existing community account. It will
        never create or submit a server application.
      </p>

      {errorNotice ? (
        <div className="auth-error-notice" role="alert">
          <strong>{errorNotice.title}</strong>
          <p>{errorNotice.body}</p>
          {errorNotice.suggestJoin && onSwitchToJoin ? (
            <button
              className="secondary-button"
              type="button"
              onClick={onSwitchToJoin}
            >
              Open Join / Request Access
            </button>
          ) : null}
        </div>
      ) : null}

      <a className="discord-login-button" href={discordLoginUrl(nextPath)}>
        Log In with Discord
      </a>

      <p className="application-disabled-note" role="note">
        Looking to join the server for the first time? Close this dialog and
        choose Join instead.
      </p>
    </AccessDialog>
  )
}
