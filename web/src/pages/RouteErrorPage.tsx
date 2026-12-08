import { Link, useRouteError } from 'react-router-dom'

export function RouteErrorPage() {
  const error = useRouteError()
  if (import.meta.env.DEV && error) {
    console.error('Route render error:', error)
  }

  return (
    <main id="main-content">
      <section className="page-shell page-content" role="alert">
        <div className="archive-empty">
          <p className="eyebrow">Unexpected error</p>
          <strong>Something went wrong</strong>
          <p>
            An unexpected error occurred while rendering this page. Try
            reloading or returning home.
          </p>
          <Link className="text-link" to="/">
            Return home
          </Link>
        </div>
      </section>
    </main>
  )
}
