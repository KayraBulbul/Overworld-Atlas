import { useEffect, useState } from 'react'
import { resolveSecureBlueMapUrl } from '../api/blueMap'
import { MapPreview } from '../components/content/MapPreview'
import { PageMasthead } from '../components/content/PageMasthead'
import { siteContent } from '../content/siteContent'

const slowLoadTimeoutMs = 12_000

type MapPageProps = {
  blueMapUrl?: string
}

export function MapPage({
  blueMapUrl = import.meta.env.VITE_BLUEMAP_URL,
}: MapPageProps) {
  const liveMapUrl = resolveSecureBlueMapUrl(blueMapUrl)
  const [frameState, setFrameState] = useState<'loading' | 'loaded' | 'slow'>(
    'loading',
  )

  useEffect(() => {
    if (!liveMapUrl) {
      return
    }
    const timer = window.setTimeout(() => {
      setFrameState((current) => (current === 'loading' ? 'slow' : current))
    }, slowLoadTimeoutMs)
    return () => window.clearTimeout(timer)
  }, [liveMapUrl])

  return (
    <>
      <PageMasthead
        index="02"
        eyebrow="World survey"
        title="The full atlas"
        description="Explore the Overworld Atlas world in full view, with builds, routes, and terrain mapped directly from the server."
        note={
          liveMapUrl
            ? 'Live HTTPS BlueMap embed served through the Overworld Atlas map proxy.'
            : 'Live HTTPS BlueMap is not configured in this environment, so a static atlas preview is shown.'
        }
      />
      <section
        className="map-page page-shell"
        aria-labelledby="map-preview-title"
      >
        <div className="map-page-toolbar">
          <div>
            <p className="eyebrow">
              {liveMapUrl ? 'Live world survey' : 'Static survey'}
            </p>
            <h2 id="map-preview-title">
              {liveMapUrl ? 'Interactive world map' : 'Known landmarks'}
            </h2>
          </div>
          {liveMapUrl ? (
            <a
              className="section-link"
              href={liveMapUrl}
              target="_blank"
              rel="noopener noreferrer"
            >
              Open full map <span aria-hidden="true">-&gt;</span>
            </a>
          ) : (
            <p>
              Secure integration pending
              <span>{siteContent.server.blueMapUrl}</span>
            </p>
          )}
        </div>

        {liveMapUrl ? (
          <div className="map-window">
            <div className="map-window-toolbar">
              <span className="map-window-title">
                <span aria-hidden="true" />
                Overworld Atlas live BlueMap
              </span>
            </div>
            <div className="bluemap-stage">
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
                    href={liveMapUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    open in new tab
                  </a>
                </p>
              ) : null}
              <iframe
                className="bluemap-frame"
                src={liveMapUrl}
                title="Overworld Atlas live world map"
                loading="eager"
                referrerPolicy="no-referrer"
                sandbox="allow-scripts allow-same-origin allow-popups"
                allow="fullscreen"
                onLoad={() => setFrameState('loaded')}
              />
            </div>
          </div>
        ) : (
          <MapPreview
            full
            ariaLabel="Full-page stylised placeholder map with settlement markers and survey routes"
          />
        )}
      </section>
    </>
  )
}
