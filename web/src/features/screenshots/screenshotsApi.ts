import {
  fetchApi,
  mutateApi,
  type PaginationMeta,
  type PlayerProfile,
} from '../../api/client'
import { parseInteger } from '../../api/pageParam'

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
  raw: string | null,
): raw is ScreenshotDimension {
  return raw !== null && Object.hasOwn(dimensionLabels, raw)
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
  return `/map?${params}`
}

export function fetchScreenshots(
  { page = 1, pageSize = 12, dimension = '' }: FetchScreenshotsParams = {},
  signal?: AbortSignal,
) {
  const params = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })
  if (dimension) {
    params.set('dimension', dimension)
  }
  return fetchApi<ScreenshotsPage>(`/screenshots?${params}`, signal)
}

export function fetchScreenshotById(id: string, signal?: AbortSignal) {
  return fetchApi<ScreenshotItem>(
    `/screenshots/${encodeURIComponent(id)}`,
    signal,
  )
}

export function fetchAccountScreenshots(signal?: AbortSignal) {
  return fetchApi<{ screenshots: ScreenshotItem[] }>(
    '/account/screenshots',
    signal,
  )
}

export function createScreenshot(payload: CreateScreenshotPayload) {
  return mutateApi<ScreenshotItem>('/screenshots', 'POST', payload)
}

export function updateScreenshot({
  id,
  payload,
}: {
  id: string
  payload: ScreenshotMetadataPayload
}) {
  return mutateApi<ScreenshotItem>(
    `/screenshots/${encodeURIComponent(id)}`,
    'PATCH',
    payload,
  )
}

export function deleteScreenshot(id: string) {
  return mutateApi(`/screenshots/${encodeURIComponent(id)}`, 'DELETE')
}

export type ScreenshotMetadataForm = {
  title: string
  caption: string
  takenDate: string
  dimension: ScreenshotDimension | ''
  coordX: string
  coordY: string
  coordZ: string
}

export const emptyScreenshotMetadata: ScreenshotMetadataForm = {
  title: '',
  caption: '',
  takenDate: '',
  dimension: '',
  coordX: '',
  coordY: '',
  coordZ: '',
}

export function parseScreenshotMetadataForm(
  values: ScreenshotMetadataForm,
):
  | { payload: ScreenshotMetadataPayload; error?: undefined }
  | { payload?: undefined; error: string } {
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
  const coordX = parseInteger(rawX)
  const coordY = parseInteger(rawY)
  const coordZ = parseInteger(rawZ)

  if (hasAnyCoord) {
    if (rawX === '' || rawZ === '') {
      return {
        error: 'Enter both X and Z coordinates when setting a location.',
      }
    }
    if (coordX === null || coordZ === null) {
      return { error: 'X and Z coordinates must be whole integers.' }
    }
    if (Math.max(Math.abs(coordX), Math.abs(coordZ)) > 30_000_000) {
      return {
        error:
          'X and Z coordinates must be between -30,000,000 and 30,000,000.',
      }
    }
    if (rawY !== '' && (coordY === null || Math.abs(coordY) > 2048)) {
      return {
        error: 'Y coordinate must be an integer between -2048 and 2048.',
      }
    }
  }

  return {
    payload: {
      title,
      caption,
      takenAt: values.takenDate.trim() || undefined,
      dimension: values.dimension || (hasAnyCoord ? 'overworld' : ''),
      coordX,
      coordY,
      coordZ,
    },
  }
}
