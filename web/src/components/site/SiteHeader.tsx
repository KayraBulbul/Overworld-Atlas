import brandLogo from '../../assets/branding/overworld-atlas-logo.webp'
import { useRef, useState } from 'react'
import { Link, NavLink } from 'react-router-dom'
import { useAccessPreview } from '../../features/access/accessContext'
import { ThemeToggle } from '../../features/theme/ThemeToggle'

const navigation = [
  { label: 'Home', to: '/', end: true },
  { label: 'Players', to: '/players', end: false },
  { label: 'Map', to: '/map', end: false },
  { label: 'Stories', to: '/stories', end: false },
  { label: 'Events', to: '/events', end: false },
  { label: 'Screenshots', to: '/screenshots', end: false },
]

export function SiteHeader() {
  const [isMenuOpen, setIsMenuOpen] = useState(false)
  const menuButtonRef = useRef<HTMLButtonElement>(null)
  const { openJoinPreview, openLoginPreview } = useAccessPreview()

  function closeMenu() {
    setIsMenuOpen(false)
  }

  return (
    <header
      className="site-header"
      onKeyDown={(event) => {
        if (event.key === 'Escape' && isMenuOpen) {
          setIsMenuOpen(false)
          menuButtonRef.current?.focus()
        }
      }}
    >
      <div className="header-inner">
        <Link className="brand" to="/" onClick={closeMenu}>
          <img
            className="brand-logo"
            src={brandLogo}
            alt="Overworld Atlas"
            width={288}
            height={163}
          />
        </Link>

        <button
          ref={menuButtonRef}
          className="menu-button"
          type="button"
          aria-label={
            isMenuOpen ? 'Close navigation menu' : 'Open navigation menu'
          }
          aria-controls="primary-navigation"
          aria-expanded={isMenuOpen}
          onClick={() => setIsMenuOpen((isOpen) => !isOpen)}
        >
          <span aria-hidden="true">{isMenuOpen ? 'Close' : 'Menu'}</span>
          <span
            className="menu-lines"
            data-open={isMenuOpen}
            aria-hidden="true"
          />
        </button>

        <nav
          id="primary-navigation"
          className="primary-navigation"
          aria-label="Primary navigation"
          data-open={isMenuOpen}
        >
          {navigation.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              onClick={closeMenu}
            >
              {item.label}
            </NavLink>
          ))}
          <button
            className="nav-join"
            type="button"
            onClick={() => {
              closeMenu()
              openJoinPreview()
            }}
          >
            Join
          </button>
        </nav>

        <div className="header-actions">
          <ThemeToggle />
          <button
            className="login-button"
            type="button"
            onClick={openLoginPreview}
          >
            Log In
          </button>
        </div>
      </div>
    </header>
  )
}
