import type { ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { ApiError } from '../../api/client'
import { ArchiveEmpty } from './ArchiveEmpty'
import { ContentState } from './ContentState'

export function DetailBody({ text }: { text: string }) {
  const paragraphs = text
    .split(/\n{2,}/)
    .map((paragraph) => paragraph.trim())
    .filter(Boolean)

  return (
    <div className="detail-body">
      {paragraphs.map((paragraph, index) => (
        <p key={index}>{paragraph}</p>
      ))}
    </div>
  )
}

type DetailShellProps<T> = {
  ariaLabel: string
  backTo: string
  backLabel: string
  loadingTitle: string
  loadingMessage: string
  notFoundTitle: string
  notFoundMessage: string
  notFoundLinkLabel: string
  errorTitle: string
  errorMessage: string
  query: {
    data: T | undefined
    isPending: boolean
    isError: boolean
    error: unknown
    refetch: () => unknown
  }
  children: (data: T) => ReactNode
}

export function DetailShell<T>({
  ariaLabel,
  backTo,
  backLabel,
  loadingTitle,
  loadingMessage,
  notFoundTitle,
  notFoundMessage,
  notFoundLinkLabel,
  errorTitle,
  errorMessage,
  query,
  children,
}: DetailShellProps<T>) {
  const isNotFound =
    query.error instanceof ApiError && query.error.status === 404

  return (
    <section className="page-shell page-content" aria-label={ariaLabel}>
      <Link className="detail-back-link" to={backTo}>
        <span aria-hidden="true">&lt;-</span> {backLabel}
      </Link>

      {query.isPending ? (
        <ContentState
          kind="loading"
          title={loadingTitle}
          message={loadingMessage}
        />
      ) : query.isError && isNotFound ? (
        <ArchiveEmpty
          eyebrow="404 / Not found"
          title={notFoundTitle}
          message={notFoundMessage}
        >
          <Link className="text-link" to={backTo}>
            {notFoundLinkLabel}
          </Link>
        </ArchiveEmpty>
      ) : query.isError && !query.data ? (
        <ContentState
          kind="error"
          title={errorTitle}
          message={errorMessage}
          actionLabel="Try again"
          onAction={() => void query.refetch()}
        />
      ) : query.data ? (
        children(query.data)
      ) : null}
    </section>
  )
}
