import type { ReactNode } from 'react'

type ToggleButtonProps = {
  pressed: boolean
  onClick: () => void
  children: ReactNode
}

export function ToggleButton({
  pressed,
  onClick,
  children,
}: ToggleButtonProps) {
  return (
    <button
      className="secondary-button"
      type="button"
      aria-pressed={pressed}
      data-active={pressed}
      onClick={onClick}
    >
      {children}
    </button>
  )
}
