import type { ComponentProps } from 'react'

type TextFieldProps = ComponentProps<'input'> & {
  label: string
  onValueChange: (value: string) => void
}

export function TextField({ label, onValueChange, ...input }: TextFieldProps) {
  return (
    <label className="editor-field">
      <span>{label}</span>
      <input
        type="text"
        onChange={(event) => onValueChange(event.target.value)}
        {...input}
      />
    </label>
  )
}
