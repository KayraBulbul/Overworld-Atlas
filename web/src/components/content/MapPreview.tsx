type MapPreviewProps = {
  full?: boolean
  ariaLabel: string
}

export function MapPreview({ full = false, ariaLabel }: MapPreviewProps) {
  return (
    <div
      className={full ? 'map-preview map-preview-full' : 'map-preview'}
      role="img"
      aria-label={ariaLabel}
    >
      <div className="map-contours" aria-hidden="true" />
      <span className="map-river" aria-hidden="true" />
      <span className="map-road road-north" aria-hidden="true" />
      <span className="map-road road-south" aria-hidden="true" />
      <span className="map-place place-main">Main settlement</span>
      <span className="map-place place-quarry">Old quarry</span>
      <span className="map-place place-harbour">Western harbour</span>
      {full ? <span className="map-place place-north">North ridge</span> : null}
      <span className="map-scale">Preview map / Not live</span>
    </div>
  )
}
