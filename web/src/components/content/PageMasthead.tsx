import { Link } from 'react-router-dom'

type PageMastheadProps = {
  title: string
  description: string
}

export function PageMasthead({ title, description }: PageMastheadProps) {
  return (
    <header className="page-masthead page-shell">
      <h1>{title}</h1>
      <div className="masthead-summary">
        <p>{description}</p>
        <Link className="text-link" to="/">
          Return to the homepage
        </Link>
      </div>
    </header>
  )
}
