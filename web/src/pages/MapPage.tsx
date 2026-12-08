import { useState } from 'react'
import { resolveSecureBlueMapUrl } from '../api/blueMap'
import { MapPreview } from '../components/content/MapPreview'
import { PageMasthead } from '../components/content/PageMasthead'
import { siteContent } from '../content/siteContent'

type MapPageProps = {
  blueMapUrl?: string
}

export function MapPage({
  blueMapUrl = import.meta.env.VITE_BLUEMAP_URL,
}: MapPageProps) {
  const liveMapUrl = resolveSecureBlueMapUrl(blueMapUrl)
  const [frameState, setFrameState] = useState<'loading' | 'loaded' | 'error'>(
    'loading',
  )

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
              <a
                className="read-more-link map-live-link"
                href={liveMapUrl}
                target="_blank"
                rel="noopener noreferrer"
              >
                New tab <span aria-hidden="true">-&gt;</span>
              </a>
            </div>
            <div className="bluemap-stage">
              {frameState === 'loading' ? (
                <p className="bluemap-status" role="status">
                  Loading live world map...
                </p>
              ) : null}
              {frameState === 'error' ? (
                <div className="archive-empty bluemap-fallback" role="alert">
                  <p className="eyebrow">Map unavailable</p>
                  <strong>Could not load the embedded map</strong>
                  <p>
                    The live BlueMap proxy did not respond inside this frame.
                    You can still open the map directly in a new tab.
                  </p>
                  <a
                    className="text-link"
                    href={liveMapUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Open BlueMap directly
                  </a>
                </div>
              ) : (
                <iframe
                  className="bluemap-frame"
                  src={liveMapUrl}
                  title="Overworld Atlas live world map"
                  loading="eager"
                  referrerPolicy="no-referrer"
                  onLoad={() => setFrameState('loaded')}
                  onError={() => setFrameState('error')}
                />
              )}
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
