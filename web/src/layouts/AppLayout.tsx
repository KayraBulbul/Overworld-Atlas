import { useEffect } from 'react'
import { Outlet, ScrollRestoration, useSearchParams } from 'react-router-dom'
import { SiteFooter } from '../components/site/SiteFooter'
import { SiteHeader } from '../components/site/SiteHeader'
import { useAccessPreview } from '../features/access/accessContext'

export function AppLayout() {
  const [searchParams, setSearchParams] = useSearchParams()
  const { openJoinPreview, openLoginPreview } = useAccessPreview()
  const authError = searchParams.get('authError')
  const joinNotice = searchParams.get('join')

  useEffect(() => {
    if (!authError && !joinNotice) {
      return
    }
    const next = new URLSearchParams(searchParams)
    if (joinNotice) {
      openJoinPreview({ notice: joinNotice })
      next.delete('join')
    } else if (authError) {
      openLoginPreview({ authError })
      next.delete('authError')
    }
    setSearchParams(next, { replace: true })
  }, [
    authError,
    joinNotice,
    openJoinPreview,
    openLoginPreview,
    searchParams,
    setSearchParams,
  ])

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
