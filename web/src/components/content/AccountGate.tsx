import type { ReactNode } from 'react'

type AccountGateProps = {
  eyebrow: string
  title: string
  message: string
  children: ReactNode
}

export function AccountGate({
  eyebrow,
  title,
  message,
  children,
}: AccountGateProps) {
  return (
    <div className="account-gate">
      <p className="eyebrow">{eyebrow}</p>
      <h2>{title}</h2>
      <p>{message}</p>
      <div className="account-gate-actions">{children}</div>
    </div>
  )
}
