import { createContext, use } from 'react'

export type JoinDialogOptions = {
  notice?: string
}

export type AccessPreviewContextValue = {
  openJoinPreview: (options?: JoinDialogOptions) => void
  openLoginPreview: (options?: {
    authError?: string
    nextPath?: string
  }) => void
}

export const AccessPreviewContext =
  createContext<AccessPreviewContextValue | null>(null)

export function useAccessPreview() {
  const context = use(AccessPreviewContext)

  if (!context) {
    throw new Error(
      'useAccessPreview must be used within AccessPreviewProvider',
    )
  }

  return context
}
