import { MapPreview } from '../components/content/MapPreview'
import { PageMasthead } from '../components/content/PageMasthead'
import { siteContent } from '../content/siteContent'

export function MapPage() {
  return (
    <>
      <PageMasthead
        index="02"
        eyebrow="World survey"
        title="The full atlas"
        description="A map-first page prepared for the live BlueMap world explorer."
        note="The current BlueMap endpoint is HTTP-only, so Phase 1 does not embed it."
      />
      <section
        className="map-page page-shell"
        aria-labelledby="map-preview-title"
      >
        <div className="map-page-toolbar">
          <div>
            <p className="eyebrow">Static survey</p>
            <h2 id="map-preview-title">Known landmarks</h2>
          </div>
          <p>
            Secure integration pending
            <span>{siteContent.server.blueMapUrl}</span>
          </p>
        </div>
        <MapPreview
          full
          ariaLabel="Full-page stylised placeholder map with settlement markers and survey routes"
        />
      </section>
    </>
  )
}
