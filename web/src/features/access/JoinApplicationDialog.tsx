import { AccessDialog } from './AccessDialog'

type JoinApplicationDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function JoinApplicationDialog({
  open,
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

      <form
        className="application-preview-form"
        onSubmit={(event) => event.preventDefault()}
      >
        <label htmlFor="minecraft-username">
          Minecraft Java username
          <input
            id="minecraft-username"
            name="minecraftUsername"
            autoComplete="off"
            placeholder="Your in-game name"
          />
        </label>

        <label htmlFor="introduction">
          Introduction or connection to the group
          <textarea
            id="introduction"
            name="introduction"
            rows={4}
            placeholder="Tell us a little about yourself"
          />
        </label>

        <label className="rules-agreement" htmlFor="rules-agreement">
          <input id="rules-agreement" name="rulesAgreement" type="checkbox" />
          <span>
            I agree to follow the server rules when their final wording is
            published.
          </span>
        </label>

        <div className="application-actions">
          <button className="discord-preview-button" type="button" disabled>
            Continue with Discord
          </button>
          <button className="submit-preview-button" type="submit" disabled>
            Submit application
          </button>
        </div>

        <p className="application-disabled-note" role="note">
          WIP
        </p>
      </form>
    </AccessDialog>
  )
}
