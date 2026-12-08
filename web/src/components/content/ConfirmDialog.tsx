import { AccessDialog } from '../../features/access/AccessDialog'

type ConfirmDialogProps = {
  open: boolean
  title: string
  description: string
  confirmLabel: string
  pendingLabel?: string
  isPending?: boolean
  onConfirm: () => void
  onClose: () => void
}

export function ConfirmDialog({
  open,
  title,
  description,
  confirmLabel,
  pendingLabel = 'Deleting...',
  isPending = false,
  onConfirm,
  onClose,
}: ConfirmDialogProps) {
  return (
    <AccessDialog
      open={open}
      onClose={onClose}
      className="confirm-dialog"
      closeLabel="Close confirmation dialog"
      titleId="confirm-dialog-title"
      descriptionId="confirm-dialog-description"
    >
      <p className="eyebrow">Confirm permanent action</p>
      <h2 id="confirm-dialog-title">{title}</h2>
      <p className="dialog-description" id="confirm-dialog-description">
        {description}
      </p>
      <div className="confirm-dialog-actions">
        <button
          className="secondary-button"
          type="button"
          onClick={onClose}
          disabled={isPending}
        >
          Cancel
        </button>
        <button
          className="danger-button"
          type="button"
          onClick={onConfirm}
          disabled={isPending}
        >
          {isPending ? pendingLabel : confirmLabel}
        </button>
      </div>
    </AccessDialog>
  )
}
