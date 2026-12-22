import type { ReactNode } from 'react'

type ArchiveEmptyProps = {
  eyebrow: string
  title: string
  message: string
  actionLabel?: string
  onAction?: () => void
  children?: ReactNode
}

export function ArchiveEmpty({
  eyebrow,
  title,
  message,
  actionLabel,
  onAction,
  children,
}: ArchiveEmptyProps) {
  return (
    <div className="archive-empty" role="status">
      <p className="eyebrow">{eyebrow}</p>
      <strong>{title}</strong>
      <p>{message}</p>
      {actionLabel ? (
        <button
          className="content-state-action"
          type="button"
          onClick={onAction}
        >
          {actionLabel}
        </button>
      ) : (
        children
      )}
    </div>
  )
}
