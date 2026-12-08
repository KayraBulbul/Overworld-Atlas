const defaultApiBaseUrl = 'http://localhost:6969/api/v1'

export type PaginationMeta = {
  page: number
  pageSize: number
  totalItems: number
  totalPages: number
  hasPrevious: boolean
  hasNext: boolean
}

export type PlayerProfile = {
  minecraftId: string
  username: string
}

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

export function apiBaseUrl() {
  return (import.meta.env.VITE_API_BASE_URL || defaultApiBaseUrl).replace(
    /\/+$/,
    '',
  )
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

export function readRequiredString(
  value: unknown,
  field: string,
  context: string,
): string {
  if (typeof value !== 'string') {
    throw new Error(`Invalid ${field} in ${context}.`)
  }

  return value
}

export function readNullableIsoString(
  value: unknown,
  field: string,
  context: string,
): string | null {
  if (value === null || value === undefined) {
    return null
  }

  if (typeof value !== 'string' || Number.isNaN(Date.parse(value))) {
    throw new Error(`Invalid ${field} in ${context}.`)
  }

  return value
}

export function readRequiredIsoString(
  value: unknown,
  field: string,
  context: string,
): string {
  if (typeof value !== 'string' || Number.isNaN(Date.parse(value))) {
    throw new Error(`Invalid ${field} in ${context}.`)
  }

  return value
}

export function readNonNegativeInteger(
  value: unknown,
  field: string,
  context: string,
): number {
  if (typeof value !== 'number' || !Number.isInteger(value) || value < 0) {
    throw new Error(`Invalid ${field} in ${context}.`)
  }

  return value
}

export function parsePlayerProfile(
  value: unknown,
  context: string,
): PlayerProfile {
  if (!isRecord(value)) {
    throw new Error(`Invalid player in ${context}.`)
  }

  const minecraftId = readRequiredString(
    value.minecraft_id,
    'minecraft_id',
    context,
  )
  const username = readRequiredString(value.username, 'username', context)

  if (minecraftId.length === 0 || username.length === 0) {
    throw new Error(`Empty player identity in ${context}.`)
  }

  return {
    minecraftId,
    username,
  }
}

export function parsePaginationMeta(
  value: Record<string, unknown>,
  context: string,
): PaginationMeta {
  const page = readNonNegativeInteger(value.page, 'page', context)
  const pageSize = readNonNegativeInteger(value.page_size, 'page_size', context)
  const totalItems = readNonNegativeInteger(
    value.total_items,
    'total_items',
    context,
  )
  const totalPages = readNonNegativeInteger(
    value.total_pages,
    'total_pages',
    context,
  )

  if (typeof value.has_previous !== 'boolean') {
    throw new Error(`Invalid has_previous in ${context}.`)
  }
  if (typeof value.has_next !== 'boolean') {
    throw new Error(`Invalid has_next in ${context}.`)
  }

  return {
    page,
    pageSize,
    totalItems,
    totalPages,
    hasPrevious: value.has_previous,
    hasNext: value.has_next,
  }
}

export async function fetchApiJson(
  path: string,
  signal?: AbortSignal,
): Promise<unknown> {
  const response = await fetch(`${apiBaseUrl()}${path}`, {
    headers: { Accept: 'application/json' },
    signal,
  })

  if (!response.ok) {
    let code = 'request_failed'
    let message = 'The request could not be completed.'

    try {
      const payload: unknown = await response.json()
      if (isRecord(payload) && isRecord(payload.error)) {
        if (typeof payload.error.code === 'string') {
          code = payload.error.code
        }
        if (typeof payload.error.message === 'string') {
          message = payload.error.message
        }
      }
    } catch {
      // Ignore malformed error body and preserve status-based fallback message.
    }

    throw new ApiError(response.status, code, message)
  }

  return response.json()
}
