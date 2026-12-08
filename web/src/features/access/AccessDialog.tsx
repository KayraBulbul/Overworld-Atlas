import { useEffect, useRef, type MouseEvent, type ReactNode } from 'react'

type AccessDialogProps = {
  open: boolean
  onClose: () => void
  className: string
  closeLabel: string
  titleId: string
  descriptionId?: string
  children: ReactNode
}

function isBackdropPoint(event: MouseEvent<HTMLDialogElement>) {
  if (event.target !== event.currentTarget) {
    return false
  }
  const rect = event.currentTarget.getBoundingClientRect()
  // In jsdom, getBoundingClientRect() returns all zeros; treat a synthetic click
  // with clientX === 0 && clientY === 0 as inside unless coordinates are outside.
  if (rect.width === 0 && rect.height === 0) {
    return false
  }
  return (
    event.clientX < rect.left ||
    event.clientX > rect.right ||
    event.clientY < rect.top ||
    event.clientY > rect.bottom
  )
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
  const downOutsideRef = useRef(false)

  useEffect(() => {
    const dialog = dialogRef.current
    if (!open || !dialog) {
      return
    }
    const returnTo =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null
    if (!dialog.open) {
      dialog.showModal()
    }
    return () => {
      if (dialog.open) {
        dialog.close()
      }
      if (returnTo?.isConnected) {
        returnTo.focus()
      }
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
      onClose={onClose}
      onCancel={(event) => {
        event.preventDefault()
        onClose()
      }}
      onKeyDown={(event) => {
        if (event.key === 'Escape' && !event.nativeEvent.isComposing) {
          event.preventDefault()
          onClose()
        }
      }}
      onPointerDown={(event) => {
        downOutsideRef.current = isBackdropPoint(event)
      }}
      onClick={(event) => {
        if (downOutsideRef.current && isBackdropPoint(event)) {
          onClose()
        }
        downOutsideRef.current = false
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
