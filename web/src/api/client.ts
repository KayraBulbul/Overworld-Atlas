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

async function parseError(response: Response): Promise<ApiError> {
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

  return new ApiError(response.status, code, message)
}

export async function fetchApi<T>(
  path: string,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(`${apiBaseUrl()}${path}`, {
    headers: { Accept: 'application/json' },
    credentials: 'include',
    signal,
  })

  if (!response.ok) {
    throw await parseError(response)
  }

  return (await response.json()) as T
}

export async function mutateApi<TResponse = void, TBody = unknown>(
  path: string,
  method: 'POST' | 'PATCH' | 'DELETE',
  body?: TBody,
  signal?: AbortSignal,
): Promise<TResponse> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
  }
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
  }

  const response = await fetch(`${apiBaseUrl()}${path}`, {
    method,
    headers,
    credentials: 'include',
    body: body !== undefined ? JSON.stringify(body) : undefined,
    signal,
  })

  if (!response.ok) {
    throw await parseError(response)
  }

  if (response.status === 204) {
    return undefined as TResponse
  }

  return (await response.json()) as TResponse
}
