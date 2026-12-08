const defaultApiBaseUrl = '/api/v1'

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

export async function fetchApi<T>(
  path: string,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(`${apiBaseUrl()}${path}`, {
    headers: { Accept: 'application/json' },
    signal,
  })

  if (!response.ok) {
    let code = 'request_failed'
    let message = 'The request could not be completed.'

    try {
      const payload = (await response.json()) as {
        error?: { code?: unknown; message?: unknown }
      }
      if (typeof payload?.error?.code === 'string') {
        code = payload.error.code
      }
      if (typeof payload?.error?.message === 'string') {
        message = payload.error.message
      }
    } catch {
      // Ignore malformed error body and preserve status-based fallback message.
    }

    throw new ApiError(response.status, code, message)
  }

  return (await response.json()) as T
}
