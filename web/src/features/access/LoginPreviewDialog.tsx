import { AccessDialog } from './AccessDialog'

type LoginPreviewDialogProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

export function LoginPreviewDialog({
  open,
  onOpenChange,
}: LoginPreviewDialogProps) {
  return (
    <AccessDialog
      open={open}
      onClose={() => onOpenChange(false)}
      className="login-dialog"
      closeLabel="Close login preview"
      titleId="login-dialog-title"
      descriptionId="login-dialog-description"
    >
      <p className="eyebrow">Member access</p>
      <h2 id="login-dialog-title">Log in as a returning member</h2>
      <p className="dialog-description" id="login-dialog-description">
        Normal Discord login will restore an existing community account. It will
        never create or submit a server application.
      </p>
      <button className="discord-preview-button" type="button" disabled>
        Log In with Discord
      </button>
      <p className="application-disabled-note" role="note">
        Member login arrives in Phase 5. To apply for server access, close this
        notice and choose Join.
      </p>
    </AccessDialog>
  )
}
