import brandLogo from '../../assets/branding/goon-squad-logo.webp'
import { Link } from 'react-router-dom'

export function SiteFooter() {
  return (
    <footer className="site-footer">
      <div className="footer-inner">
        <Link className="footer-brand" to="/">
          <img src={brandLogo} alt="Overworld Atlas" width={288} height={172} />
        </Link>
        <nav className="footer-links" aria-label="Footer navigation">
          <Link to="/map">Map</Link>
          <Link to="/stories">Archive</Link>
          <Link to="/events">Events</Link>
        </nav>
      </div>
    </footer>
  )
}
