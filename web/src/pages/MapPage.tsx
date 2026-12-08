import { resolveSecureBlueMapUrl } from '../api/blueMap'
import { BlueMapFrame } from '../components/content/BlueMapFrame'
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
            <BlueMapFrame src={liveMapUrl} />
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
