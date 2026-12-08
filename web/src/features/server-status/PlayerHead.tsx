import { useState } from 'react'
import { buildPlayerHeadUrl, playerHeadFallbackUrl } from './serverStatusApi'

type PlayerHeadProps = {
  uuid: string
  size?: 'compact' | 'large'
  className?: string
}

export function PlayerHead({
  uuid,
  size = 'compact',
  className,
}: PlayerHeadProps) {
  const [failedUuid, setFailedUuid] = useState<string | null>(null)
  const usingFallback = failedUuid === uuid
  const baseClass =
    size === 'large' ? 'player-avatar player-avatar-large' : 'player-avatar'

  return (
    <span className={className ? `${baseClass} ${className}` : baseClass}>
      <img
        className="player-head-image"
        src={usingFallback ? playerHeadFallbackUrl : buildPlayerHeadUrl(uuid)}
        alt=""
        width={size === 'large' ? 72 : 40}
        height={size === 'large' ? 72 : 40}
        loading="lazy"
        onError={() => {
          if (!usingFallback) {
            setFailedUuid(uuid)
          }
        }}
      />
    </span>
  )
}
