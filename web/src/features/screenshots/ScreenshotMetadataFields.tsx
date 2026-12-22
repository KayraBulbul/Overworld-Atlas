import type { ChangeEvent, Dispatch, SetStateAction } from 'react'
import { dimensionLabels, type ScreenshotMetadataForm } from './screenshotsApi'

type ScreenshotMetadataFieldsProps = {
  values: ScreenshotMetadataForm
  onChange: Dispatch<SetStateAction<ScreenshotMetadataForm>>
  isNew?: boolean
  disabled?: boolean
}

export function ScreenshotMetadataFields({
  values,
  onChange,
  isNew = false,
  disabled,
}: ScreenshotMetadataFieldsProps) {
  const optional = isNew ? ' (optional)' : ''

  function bind(field: keyof ScreenshotMetadataForm, placeholder?: string) {
    return {
      disabled,
      placeholder: isNew ? placeholder : undefined,
      value: values[field],
      onChange: ({
        target: { value },
      }: ChangeEvent<
        HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement
      >) => onChange((current) => ({ ...current, [field]: value })),
    }
  }

  return (
    <>
      <label className="editor-field">
        <span>Title</span>
        <input
          type="text"
          required
          minLength={3}
          maxLength={160}
          {...bind('title', 'e.g. First light over Goon Mountain')}
        />
      </label>

      <label className="editor-field">
        <span>Caption (optional)</span>
        <textarea
          maxLength={1000}
          rows={3}
          {...bind(
            'caption',
            'Add notes about the build, shaders, or players in the frame.',
          )}
        />
      </label>

      <div className="editor-field-grid">
        <label className="editor-field">
          <span>Date taken{optional}</span>
          <input type="date" {...bind('takenDate')} />
        </label>
        <label className="editor-field">
          <span>Dimension{optional}</span>
          <select {...bind('dimension')}>
            <option value="">Not specified</option>
            {Object.entries(dimensionLabels).map(([value, label]) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="coord-field-grid">
        <label className="editor-field">
          <span>X{optional}</span>
          <input type="number" step={1} {...bind('coordX', '-1129')} />
        </label>
        <label className="editor-field">
          <span>Y{optional}</span>
          <input type="number" step={1} {...bind('coordY', '119')} />
        </label>
        <label className="editor-field">
          <span>Z{optional}</span>
          <input type="number" step={1} {...bind('coordZ', '1030')} />
        </label>
      </div>
    </>
  )
}
