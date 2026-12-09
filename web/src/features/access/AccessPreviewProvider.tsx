import { useCallback, useState } from 'react'
import type { ReactNode } from 'react'
import { AccessPreviewContext, type JoinDialogOptions } from './accessContext'
import { JoinApplicationDialog } from './JoinApplicationDialog'
import { LoginPreviewDialog } from './LoginPreviewDialog'

type OpenDialog = 'join' | 'login' | null

export function AccessPreviewProvider({ children }: { children: ReactNode }) {
  const [openDialog, setOpenDialog] = useState<OpenDialog>(null)
  const [joinNotice, setJoinNotice] = useState<string | null>(null)
  const [loginError, setLoginError] = useState<string | null>(null)
  const [loginNextPath, setLoginNextPath] = useState<string>('/account')

  const openJoinPreview = useCallback((options?: JoinDialogOptions) => {
    setLoginError(null)
    setJoinNotice(options?.notice ?? null)
    setOpenDialog('join')
  }, [])

  const openLoginPreview = useCallback(
    (options?: { authError?: string; nextPath?: string }) => {
      setJoinNotice(null)
      setLoginError(options?.authError ?? null)
      setLoginNextPath(options?.nextPath ?? '/account')
      setOpenDialog('login')
    },
    [],
  )

  return (
    <AccessPreviewContext
      value={{
        openJoinPreview,
        openLoginPreview,
      }}
    >
      {children}
      <JoinApplicationDialog
        open={openDialog === 'join'}
        notice={joinNotice}
        onSwitchToLogin={() => openLoginPreview()}
        onOpenChange={(isOpen) => {
          if (!isOpen) {
            setJoinNotice(null)
          }
          setOpenDialog(isOpen ? 'join' : null)
        }}
      />
      <LoginPreviewDialog
        open={openDialog === 'login'}
        authError={loginError}
        nextPath={loginNextPath}
        onSwitchToJoin={() => openJoinPreview()}
        onOpenChange={(isOpen) => {
          if (!isOpen) {
            setLoginError(null)
          }
          setOpenDialog(isOpen ? 'login' : null)
        }}
      />
    </AccessPreviewContext>
  )
}
