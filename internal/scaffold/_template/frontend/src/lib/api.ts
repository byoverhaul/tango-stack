export const API_BASE_URL: string =
  (import.meta.env.VITE_API_URL as string | undefined) ??
  'http://localhost:8080'

/** Readable cookie the API sets for double-submit CSRF. */
const CSRF_COOKIE = '__TANGO_NAME___csrf'

const SAFE_METHODS = new Set(['GET', 'HEAD', 'OPTIONS'])

const REFRESH_PATH = '/api/auth/refresh'

/** A 401 from these is a real answer, so it must not trigger a refresh. */
const NO_REFRESH_PATHS = new Set([
  REFRESH_PATH,
  '/api/auth/login',
  '/api/auth/logout',
])

export class ApiError extends Error {
  status: number

  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

interface ApiFetchOptions {
  method?: string
  body?: unknown
  signal?: AbortSignal
}

function isErrorPayload(value: unknown): value is { error: string } {
  return (
    typeof value === 'object' &&
    value !== null &&
    'error' in value &&
    typeof value.error === 'string'
  )
}

function readCsrfToken(): string | null {
  if (typeof document === 'undefined') return null

  const prefix = `${CSRF_COOKIE}=`
  const cookie = document.cookie
    .split('; ')
    .find((entry) => entry.startsWith(prefix))

  return cookie ? cookie.slice(prefix.length) : null
}

/**
 * The API sets the CSRF cookie together with the httpOnly session cookies, so
 * its presence means there is probably a session worth asking the API about.
 */
export function hasSessionCookie(): boolean {
  return readCsrfToken() !== null
}

/**
 * Refresh tokens are single-use. Concurrent 401s share one refresh so they do
 * not race each other and invalidate the session.
 */
let refreshPromise: Promise<boolean> | null = null

function ensureRefreshed(): Promise<boolean> {
  refreshPromise ??= rawFetch(REFRESH_PATH, 'POST')
    .then((response) => response.ok)
    .catch(() => false)
    .finally(() => {
      refreshPromise = null
    })

  return refreshPromise
}

function rawFetch(
  path: string,
  method: string,
  body?: unknown,
  signal?: AbortSignal,
): Promise<Response> {
  const headers: Record<string, string> = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  if (!SAFE_METHODS.has(method)) {
    const csrf = readCsrfToken()
    if (csrf) headers['X-CSRF-Token'] = csrf
  }

  return fetch(`${API_BASE_URL}${path}`, {
    method,
    headers,
    credentials: 'include',
    signal,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })
}

/**
 * Calls the Go API with the cookie session. When the short-lived access token
 * has expired, it refreshes the session once and replays the request.
 */
export async function apiFetch<T>(
  path: string,
  { method = 'GET', body, signal }: ApiFetchOptions = {},
): Promise<T> {
  let response = await rawFetch(path, method, body, signal)

  if (
    response.status === 401 &&
    !NO_REFRESH_PATHS.has(path) &&
    (await ensureRefreshed())
  ) {
    response = await rawFetch(path, method, body, signal)
  }

  if (!response.ok) {
    const payload: unknown = await response.json().catch(() => null)

    throw new ApiError(
      response.status,
      isErrorPayload(payload)
        ? payload.error
        : `request failed with status ${response.status}`,
    )
  }

  if (response.status === 204) return undefined as T
  return (await response.json()) as T
}
