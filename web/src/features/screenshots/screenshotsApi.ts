import {
  fetchApi,
  mutateApi,
  type PaginationMeta,
  type PlayerProfile,
} from '../../api/client'

export type ScreenshotDimension = 'overworld' | 'nether' | 'end'

export type ScreenshotCoordinates = {
  x: number
  y?: number | null
  z: number
}

export type ScreenshotItem = {
  id: string
  title: string
  caption: string
  imageUrl: string
  thumbUrl: string
  width: number
  height: number
  takenAt: string
  createdAt: string
  dimension: ScreenshotDimension | null
  coordinates: ScreenshotCoordinates | null
  uploader: PlayerProfile
  canManage: boolean
}

export type ScreenshotsPage = PaginationMeta & {
  screenshots: ScreenshotItem[]
}

export type FetchScreenshotsParams = {
  page?: number
  pageSize?: number
  dimension?: ScreenshotDimension | ''
}

export type ScreenshotMetadataPayload = {
  title: string
  caption?: string
  takenAt?: string
  dimension?: ScreenshotDimension | ''
  coordX?: number | null
  coordY?: number | null
  coordZ?: number | null
}

export type CreateScreenshotPayload = ScreenshotMetadataPayload & {
  uploadId: string
}

export const dimensionLabels: Record<ScreenshotDimension, string> = {
  overworld: 'Overworld',
  nether: 'Nether',
  end: 'The End',
}

export function isScreenshotDimension(
  raw: string | null | undefined,
): raw is ScreenshotDimension {
  return raw === 'overworld' || raw === 'nether' || raw === 'end'
}

export function formatScreenshotCoords(coords: ScreenshotCoordinates): string {
  if (typeof coords.y === 'number') {
    return `${coords.x}, ${coords.y}, ${coords.z}`
  }
  return `${coords.x}, ${coords.z}`
}

export function buildScreenshotMapLink(
  screenshot: Pick<ScreenshotItem, 'dimension' | 'coordinates'>,
): string | null {
  if (screenshot.dimension !== 'overworld' || !screenshot.coordinates) {
    return null
  }
  const params = new URLSearchParams({
    x: String(screenshot.coordinates.x),
    z: String(screenshot.coordinates.z),
  })
  if (typeof screenshot.coordinates.y === 'number') {
    params.set('y', String(screenshot.coordinates.y))
  }
  return `/map?${params.toString()}`
}

export function fetchScreenshots(
  { page = 1, pageSize = 12, dimension = '' }: FetchScreenshotsParams = {},
  signal?: AbortSignal,
): Promise<ScreenshotsPage> {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })
  if (dimension) {
    params.set('dimension', dimension)
  }
  return fetchApi<ScreenshotsPage>(`/screenshots?${params.toString()}`, signal)
}

export function fetchScreenshotById(
  id: string,
  signal?: AbortSignal,
): Promise<ScreenshotItem> {
  return fetchApi<ScreenshotItem>(
    `/screenshots/${encodeURIComponent(id)}`,
    signal,
  )
}

export function fetchAccountScreenshots(
  signal?: AbortSignal,
): Promise<{ screenshots: ScreenshotItem[] }> {
  return fetchApi<{ screenshots: ScreenshotItem[] }>(
    '/account/screenshots',
    signal,
  )
}

export function createScreenshot(
  payload: CreateScreenshotPayload,
): Promise<ScreenshotItem> {
  return mutateApi<ScreenshotItem>('/screenshots', 'POST', payload)
}

export function updateScreenshot(
  id: string,
  payload: ScreenshotMetadataPayload,
): Promise<ScreenshotItem> {
  return mutateApi<ScreenshotItem>(
    `/screenshots/${encodeURIComponent(id)}`,
    'PATCH',
    payload,
  )
}

export function deleteScreenshot(id: string): Promise<void> {
  return mutateApi<void>(`/screenshots/${encodeURIComponent(id)}`, 'DELETE')
}

const strictIntPattern = /^-?\d+$/

export function parseScreenshotMetadataForm(values: {
  title: string
  caption: string
  takenDate: string
  dimension: ScreenshotDimension | ''
  coordX: string
  coordY: string
  coordZ: string
}): { payload?: ScreenshotMetadataPayload; error?: string } {
  const title = values.title.trim()
  const titleRunes = Array.from(title).length
  if (titleRunes < 3 || titleRunes > 160) {
    return { error: 'Title must be between 3 and 160 characters.' }
  }

  const caption = values.caption.trim()
  if (Array.from(caption).length > 1000) {
    return { error: 'Caption must be 1,000 characters or fewer.' }
  }

  const rawX = values.coordX.trim()
  const rawY = values.coordY.trim()
  const rawZ = values.coordZ.trim()
  const hasAnyCoord = rawX !== '' || rawY !== '' || rawZ !== ''

  let coordX: number | null = null
  let coordY: number | null = null
  let coordZ: number | null = null

  if (hasAnyCoord) {
    if (rawX === '' || rawZ === '') {
      return {
        error: 'Enter both X and Z coordinates when setting a location.',
      }
    }
    if (!strictIntPattern.test(rawX) || !strictIntPattern.test(rawZ)) {
      return { error: 'X and Z coordinates must be whole integers.' }
    }
    const parsedX = Number(rawX)
    const parsedZ = Number(rawZ)
    if (!Number.isSafeInteger(parsedX) || !Number.isSafeInteger(parsedZ)) {
      return { error: 'X and Z coordinates must be whole integers.' }
    }
    if (
      parsedX < -30_000_000 ||
      parsedX > 30_000_000 ||
      parsedZ < -30_000_000 ||
      parsedZ > 30_000_000
    ) {
      return {
        error:
          'X and Z coordinates must be between -30,000,000 and 30,000,000.',
      }
    }
    coordX = parsedX
    coordZ = parsedZ

    if (rawY !== '') {
      if (!strictIntPattern.test(rawY)) {
        return {
          error: 'Y coordinate must be an integer between -2048 and 2048.',
        }
      }
      const parsedY = Number(rawY)
      if (!Number.isSafeInteger(parsedY) || parsedY < -2048 || parsedY > 2048) {
        return {
          error: 'Y coordinate must be an integer between -2048 and 2048.',
        }
      }
      coordY = parsedY
    }
  }

  const dimension =
    values.dimension || (hasAnyCoord ? ('overworld' as const) : '')

  return {
    payload: {
      title,
      caption,
      takenAt: values.takenDate.trim() || undefined,
      dimension,
      coordX,
      coordY,
      coordZ,
    },
  }
}
