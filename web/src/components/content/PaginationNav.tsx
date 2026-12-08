import type { PaginationMeta } from '../../api/client'

type PaginationNavProps = {
  meta: PaginationMeta
  onPageChange: (nextPage: number) => void
  label?: string
}

export function PaginationNav({
  meta,
  onPageChange,
  label = 'Pagination',
}: PaginationNavProps) {
  if (meta.totalPages <= 1 && !meta.hasPrevious && !meta.hasNext) {
    return null
  }

  return (
    <nav className="pagination-nav" aria-label={label}>
      <button
        className="pagination-button"
        type="button"
        disabled={!meta.hasPrevious}
        onClick={() => onPageChange(Math.max(1, meta.page - 1))}
      >
        Previous
      </button>
      <p className="pagination-summary">
        Page {meta.page} of {Math.max(meta.totalPages, 1)}
      </p>
      <button
        className="pagination-button"
        type="button"
        disabled={!meta.hasNext}
        onClick={() => onPageChange(meta.page + 1)}
      >
        Next
      </button>
    </nav>
  )
}
