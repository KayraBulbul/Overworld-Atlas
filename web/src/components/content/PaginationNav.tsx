import { tw } from '../../styles/tailwindStyles'

type PaginationNavProps = {
  page: number
  totalPages: number
  hasPrevious: boolean
  hasNext: boolean
  onPageChange: (nextPage: number) => void
  label?: string
}

export function PaginationNav({
  page,
  totalPages,
  hasPrevious,
  hasNext,
  onPageChange,
  label = 'Pagination',
}: PaginationNavProps) {
  if (totalPages <= 1 && !hasPrevious && !hasNext) {
    return null
  }

  return (
    <nav className={tw('pagination-nav')} aria-label={label}>
      <button
        className={tw('pagination-button')}
        type="button"
        disabled={!hasPrevious}
        onClick={() => onPageChange(Math.max(1, page - 1))}
      >
        Previous
      </button>
      <p className={tw('pagination-summary')}>
        Page {page} of {Math.max(totalPages, 1)}
      </p>
      <button
        className={tw('pagination-button')}
        type="button"
        disabled={!hasNext}
        onClick={() => onPageChange(page + 1)}
      >
        Next
      </button>
    </nav>
  )
}
