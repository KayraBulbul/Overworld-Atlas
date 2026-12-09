import { useEffect, useState } from 'react'

const slowLoadTimeoutMs = 12_000

type BlueMapFrameProps = {
  src: string
  title?: string
  variant?: 'full' | 'embedded'
  locked?: boolean
}

export function BlueMapFrame({
  src,
  title = 'Overworld Atlas live world map',
  variant = 'full',
  locked = false,
}: BlueMapFrameProps) {
  const [frameState, setFrameState] = useState<'loading' | 'loaded' | 'slow'>(
    'loading',
  )

  useEffect(() => {
    setFrameState('loading')
    const timer = window.setTimeout(() => {
      setFrameState((current) => (current === 'loading' ? 'slow' : current))
    }, slowLoadTimeoutMs)
    return () => window.clearTimeout(timer)
  }, [src])

  const stageClass = locked
    ? 'bluemap-stage bluemap-stage-locked'
    : 'bluemap-stage'

  const frameClass = locked
    ? 'bluemap-frame bluemap-frame-locked'
    : variant === 'embedded'
      ? 'bluemap-frame bluemap-frame-embedded'
      : 'bluemap-frame'

  return (
    <div className={stageClass}>
      {frameState === 'loading' ? (
        <p className="bluemap-status" role="status">
          Loading live world map...
        </p>
      ) : null}
      {frameState === 'slow' ? (
        <p className="bluemap-status" role="status">
          Taking longer than usual —{' '}
          <a
            className="text-link"
            href={src}
            target="_blank"
            rel="noopener noreferrer"
          >
            open in new tab
          </a>
        </p>
      ) : null}
      <iframe
        className={frameClass}
        src={src}
        title={title}
        loading="eager"
        inert={locked || undefined}
        aria-hidden={locked || undefined}
        tabIndex={locked ? -1 : undefined}
        referrerPolicy="no-referrer"
        sandbox={
          locked
            ? 'allow-scripts allow-same-origin'
            : 'allow-scripts allow-same-origin allow-popups'
        }
        allow={locked ? undefined : 'fullscreen'}
        onLoad={() => setFrameState('loaded')}
      />
    </div>
  )
}
