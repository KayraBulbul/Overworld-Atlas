import { useEffect, useRef, type ReactNode } from 'react'

type AccessDialogProps = {
  open: boolean
  onClose: () => void
  className: string
  closeLabel: string
  titleId: string
  descriptionId: string
  children: ReactNode
}

export function AccessDialog({
  open,
  onClose,
  className,
  closeLabel,
  titleId,
  descriptionId,
  children,
}: AccessDialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null)

  useEffect(() => {
    const dialog = dialogRef.current
    if (!dialog) {
      return
    }
    if (open) {
      if (!dialog.open) {
        dialog.showModal()
      }
    } else if (dialog.open) {
      dialog.close()
    }
  }, [open])

  if (!open) {
    return null
  }

  return (
    <dialog
      ref={dialogRef}
      className={`access-dialog ${className}`}
      aria-labelledby={titleId}
      aria-describedby={descriptionId}
      onCancel={(event) => {
        event.preventDefault()
        onClose()
      }}
      onKeyDown={(event) => {
        if (event.key === 'Escape') {
          event.preventDefault()
          onClose()
        }
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          onClose()
        }
      }}
    >
      <button
        className="dialog-close"
        type="button"
        aria-label={closeLabel}
        onClick={onClose}
      >
        <svg aria-hidden="true" viewBox="0 0 24 24">
          <path d="m6 6 12 12M18 6 6 18" />
        </svg>
      </button>
      {children}
    </dialog>
  )
}
