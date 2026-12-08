import { useEffect } from 'react'
import { Outlet, ScrollRestoration, useSearchParams } from 'react-router-dom'
import { SiteFooter } from '../components/site/SiteFooter'
import { SiteHeader } from '../components/site/SiteHeader'
import { useAccessPreview } from '../features/access/accessContext'

export function AppLayout() {
  const [searchParams, setSearchParams] = useSearchParams()
  const { openLoginPreview } = useAccessPreview()
  const authError = searchParams.get('authError')

  useEffect(() => {
    if (!authError) {
      return
    }
    openLoginPreview({ authError })
    const next = new URLSearchParams(searchParams)
    next.delete('authError')
    setSearchParams(next, { replace: true })
  }, [authError, openLoginPreview, searchParams, setSearchParams])

  return (
    <>
      <a className="skip-link" href="#main-content">
        Skip to content
      </a>
      <ScrollRestoration />
      <SiteHeader />
      <main id="main-content">
        <Outlet />
      </main>
      <SiteFooter />
    </>
  )
}
