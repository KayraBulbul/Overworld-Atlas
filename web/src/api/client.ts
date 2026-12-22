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

export function describeError(error: unknown, fallback: string): string {
  return error instanceof ApiError ? error.message : fallback
}

async function request(path: string, init: RequestInit): Promise<Response> {
  const response = await fetch(`${apiBaseUrl()}${path}`, {
    credentials: 'include',
    ...init,
  })
  if (!response.ok) {
    throw await parseError(response)
  }
  return response
}

export async function fetchApi<T>(
  path: string,
  signal?: AbortSignal,
): Promise<T> {
  const response = await request(path, {
    headers: { Accept: 'application/json' },
    signal,
  })
  return (await response.json()) as T
}

export async function mutateApi<T = void>(
  path: string,
  method: 'POST' | 'PATCH' | 'DELETE',
  body?: unknown,
): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) {
    headers['Content-Type'] = 'application/json'
  }

  const response = await request(path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
  return (response.status === 204 ? undefined : await response.json()) as T
}
