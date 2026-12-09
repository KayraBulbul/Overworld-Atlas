import brandLogo from '../../assets/branding/goon-squad-logo.webp'
import { useRef, useState } from 'react'
import { Link, NavLink, useLocation } from 'react-router-dom'
import { useAccessPreview } from '../../features/access/accessContext'
import { useAdminApplications } from '../../features/applications/useApplications'
import { useAuth } from '../../features/auth/authContext'
import { PlayerHead } from '../../features/server-status/PlayerHead'
import { ThemeToggle } from '../../features/theme/ThemeToggle'

const navigation = [
  { label: 'Home', to: '/', end: true },
  { label: 'Players', to: '/players', end: false },
  { label: 'Map', to: '/map', end: false },
  { label: 'Stories', to: '/stories', end: false },
  { label: 'Events', to: '/events', end: false },
  { label: 'Screenshots', to: '/screenshots', end: false },
]

function AdminNavLink({ onClick }: { onClick: () => void }) {
  const pendingQuery = useAdminApplications('pending', true)
  const pendingCount = pendingQuery.data?.pendingCount ?? 0

  return (
    <NavLink className="nav-admin-link" to="/admin" onClick={onClick}>
      <span>Admin</span>
      {pendingCount > 0 ? (
        <span className="nav-badge">
          {pendingCount}
          <span className="sr-only"> pending applications</span>
        </span>
      ) : null}
    </NavLink>
  )
}

export function SiteHeader() {
  const [isMenuOpen, setIsMenuOpen] = useState(false)
  const menuButtonRef = useRef<HTMLButtonElement>(null)
  const location = useLocation()
  const { openJoinPreview, openLoginPreview } = useAccessPreview()
  const { user } = useAuth()

  function closeMenu() {
    setIsMenuOpen(false)
  }

  const accountLabel =
    user?.player?.username ??
    user?.discordGlobalName ??
    user?.discordUsername ??
    'Account'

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
            height={172}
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
          {user?.role === 'admin' ? <AdminNavLink onClick={closeMenu} /> : null}
          {!user ? (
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
          ) : user.role === 'applicant' ? (
            <NavLink className="nav-join" to="/account" onClick={closeMenu}>
              Application status
            </NavLink>
          ) : null}
        </nav>

        <div className="header-actions">
          <ThemeToggle />
          {user ? (
            <Link
              className="login-button account-header-link"
              to="/account"
              onClick={closeMenu}
            >
              {user.player ? (
                <PlayerHead
                  uuid={user.player.minecraftId}
                  className="account-header-head"
                />
              ) : null}
              <span>{accountLabel}</span>
            </Link>
          ) : (
            <button
              className="login-button"
              type="button"
              onClick={() =>
                openLoginPreview({
                  nextPath:
                    location.pathname === '/' ? '/account' : location.pathname,
                })
              }
            >
              Log In
            </button>
          )}
        </div>
      </div>
    </header>
  )
}
