import { Link, useSearchParams } from 'react-router-dom'
import { resolveSecureBlueMapUrl } from '../api/blueMap'
import { BlueMapFrame } from '../components/content/BlueMapFrame'
import { MapPreview } from '../components/content/MapPreview'
import { PageMasthead } from '../components/content/PageMasthead'
import { siteContent } from '../content/siteContent'

type MapPageProps = {
  blueMapUrl?: string
}

function parseIntParam(
  raw: string | null,
  min: number,
  max: number,
): number | null {
  if (!raw || !/^-?\d+$/.test(raw.trim())) {
    return null
  }
  const value = Number(raw.trim())
  if (!Number.isSafeInteger(value) || value < min || value > max) {
    return null
  }
  return value
}

export function MapPage({
  blueMapUrl = import.meta.env.VITE_BLUEMAP_URL,
}: MapPageProps) {
  const [searchParams] = useSearchParams()
  const coordX = parseIntParam(searchParams.get('x'), -30_000_000, 30_000_000)
  const coordZ = parseIntParam(searchParams.get('z'), -30_000_000, 30_000_000)
  const coordY = parseIntParam(searchParams.get('y'), -2048, 2048)

  const hasTargetCoords = coordX !== null && coordZ !== null
  const targetHash = hasTargetCoords
    ? `#${siteContent.server.blueMapOverworldId}:${coordX}:${coordY ?? 64}:${coordZ}:250:0:0:0:0:perspective`
    : siteContent.server.blueMapFullHash

  const liveMapUrl = resolveSecureBlueMapUrl(blueMapUrl, targetHash)

  return (
    <>
      <PageMasthead
        title="The full atlas"
        description="Explore GoonSquadSMP."
      />
      <section
        className="map-page page-shell"
        aria-labelledby="map-preview-title"
      >
        <div className="map-page-toolbar">
          <h2 id="map-preview-title">
            {liveMapUrl ? 'Interactive world map' : 'Known landmarks'}
          </h2>
          {liveMapUrl ? (
            <div className="map-page-actions">
              {hasTargetCoords ? (
                <Link className="secondary-button" to="/map">
                  Reset view
                </Link>
              ) : null}
              <a
                className="section-link"
                href={liveMapUrl}
                target="_blank"
                rel="noopener noreferrer"
              >
                Open full map <span aria-hidden="true">-&gt;</span>
              </a>
            </div>
          ) : (
            <p>
              Secure integration pending
              <span>{siteContent.server.blueMapUrl}</span>
            </p>
          )}
        </div>

        {hasTargetCoords ? (
          <p className="map-coordinate-banner" role="status">
            Focused on Overworld coordinates{' '}
            <strong>
              {coordY !== null
                ? `${coordX}, ${coordY}, ${coordZ}`
                : `${coordX}, ${coordZ}`}
            </strong>
          </p>
        ) : null}

        {liveMapUrl ? (
          <div className="map-window">
            <div className="map-window-toolbar">
              <span className="map-window-title">
                <span aria-hidden="true" />
                Live BlueMap
              </span>
            </div>
            <BlueMapFrame key={liveMapUrl} src={liveMapUrl} />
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
