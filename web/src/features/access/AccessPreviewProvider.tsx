import { useMemo, useState } from 'react'
import type { ReactNode } from 'react'
import {
  AccessPreviewContext,
  type AccessPreviewContextValue,
} from './accessContext'
import { JoinApplicationDialog } from './JoinApplicationDialog'
import { LoginPreviewDialog } from './LoginPreviewDialog'

type OpenDialog = 'join' | 'login' | null

export function AccessPreviewProvider({ children }: { children: ReactNode }) {
  const [openDialog, setOpenDialog] = useState<OpenDialog>(null)
  const [joinNotice, setJoinNotice] = useState<string | null>(null)
  const [loginError, setLoginError] = useState<string | null>(null)
  const [loginNextPath, setLoginNextPath] = useState<string>('/account')

  const actions = useMemo<AccessPreviewContextValue>(
    () => ({
      openJoinPreview(options) {
        setLoginError(null)
        setJoinNotice(options?.notice ?? null)
        setOpenDialog('join')
      },
      openLoginPreview(options) {
        setJoinNotice(null)
        setLoginError(options?.authError ?? null)
        setLoginNextPath(options?.nextPath ?? '/account')
        setOpenDialog('login')
      },
    }),
    [],
  )

  return (
    <AccessPreviewContext value={actions}>
      {children}
      <JoinApplicationDialog
        open={openDialog === 'join'}
        notice={joinNotice}
        onSwitchToLogin={() => actions.openLoginPreview()}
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
        onSwitchToJoin={() => actions.openJoinPreview()}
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
