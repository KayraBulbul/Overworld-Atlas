import { useEffect, useState } from 'react'

const slowLoadTimeoutMs = 12_000

type BlueMapFrameProps = {
  src: string
  title?: string
  variant?: 'full' | 'embedded' | 'vantage'
}

export function BlueMapFrame({
  src,
  title = 'Overworld Atlas live world map',
  variant = 'full',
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

  const isVantage = variant === 'vantage'

  const stageClass = isVantage
    ? 'bluemap-stage bluemap-stage-vantage'
    : 'bluemap-stage'

  const frameClass = isVantage
    ? 'bluemap-frame bluemap-frame-vantage'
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
        referrerPolicy="no-referrer"
        sandbox={
          isVantage
            ? 'allow-scripts allow-same-origin'
            : 'allow-scripts allow-same-origin allow-popups'
        }
        allow={isVantage ? undefined : 'fullscreen'}
        onLoad={() => setFrameState('loaded')}
      />
    </div>
  )
}
