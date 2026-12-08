import { Link } from 'react-router-dom'
import { tw } from '../styles/tailwindStyles'

export function RouteErrorPage() {
  return (
    <section className={tw('page-shell page-content')} role="alert">
      <div className={tw('archive-empty')}>
        <p className={tw('eyebrow')}>Unexpected error</p>
        <strong>Something went wrong</strong>
        <p>
          An unexpected error occurred while rendering this page. Try reloading
          or returning home.
        </p>
        <Link className={tw('text-link')} to="/">
          Return home
        </Link>
      </div>
    </section>
  )
}
