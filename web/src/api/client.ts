// Shared HTTP client for all API calls.
//
// Responsibilities: attach credentials and CSRF headers, transparently refresh
// an expired session once, and normalize every failure into ApiFailure carrying
// the server's trace_id. No component should call fetch() directly.
//
// Side effects: network requests and (on unrecoverable 401) a redirect to /login.
import type { APIError, LoginResponse } from '../types/api'
import { config } from '../config'

const BASE = config.apiBase

// ApiFailure is the normalized error thrown by every request helper.
// Constructor parameters: status (HTTP code), code (server business code),
//   message (display-safe server text), traceId (optional audit trace id).
// Side effect: sets name='ApiFailure' for easy checks. Use instanceof to test.
export class ApiFailure extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public traceId?: string,
  ) {
    super(message)
    this.name = 'ApiFailure'
  }
}

// Module-level singleton for the in-flight refresh request. When several
// requests get 401 simultaneously they all await this SAME promise instead of
// firing parallel refreshes; finally() clears it for the next expiry.
let refreshing: Promise<boolean> | null = null

// Refresh uses the HttpOnly cookie, so JS never sees a refresh token. The
// singleton promise prevents concurrent 401s from firing parallel refreshes.
// refreshSession POSTs to /auth/refresh using the HttpOnly refresh cookie.
// Returns true if the server accepted it (new access cookie set), false otherwise.
// No token is read or stored in JS — the browser sends the cookie automatically.
// Side effect: one network POST; server sets new Set-Cookie headers.
async function refreshSession(): Promise<boolean> {
  // HttpOnly refresh cookie is sent automatically; no token exists in JS.
  const res = await fetch(`${BASE}/auth/refresh`, {
    method: 'POST',
    headers: { Accept: 'application/json' },
    credentials: 'include',
  })
  return res.ok
}

// Double-submit CSRF: the readable cookie value is echoed in a header on
// writes. An attacker on another origin cannot read the cookie to forge it.
// csrfToken reads the double-submit CSRF cookie from document.cookie.
// Returns its decoded value, or '' when absent. The name is '__Host-winter_csrf'
// over HTTPS (prod) and 'winter_csrf' over plain HTTP (dev), matching the server.
// Side effect: none. Note: this cookie is deliberately non-HttpOnly so JS can
// echo it into X-CSRF-Token; other origins cannot read it.
function csrfToken(): string {
  const prefix = location.protocol === 'https:' ? '__Host-' : ''
  const name = prefix + 'winter_csrf'
  const match = document.cookie.match(new RegExp('(^|; )' + name + '=([^;]*)'))
  return match ? decodeURIComponent(match[2]) : ''
}

// Single request pipeline: adds credentials and CSRF, retries once after a
// 401 refresh, and surfaces ApiFailure with the server trace_id for support.
// request is the single pipeline every API helper goes through.
// Parameters: path (relative to config.apiBase), init (fetch options; bodies are
//   JSON strings), retry (internal flag: allow one refresh-and-replay on 401).
// Returns: parsed JSON body, or undefined for 204.
// Flow: add Accept/Content-Type and X-CSRF-Token on writes → fetch with
//   credentials → on 401 await singleton refresh then replay once → on other
//   errors throw ApiFailure with server code/message/trace_id.
// Side effects: network I/O; possible redirect to /login when refresh fails.
// Note: the "one retry" policy lives here only — do not add retries in helpers.
async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body) headers.set('Content-Type', 'application/json')
  // Double-submit CSRF for cookie-authenticated writes.
  const token = csrfToken()
  if (token && init.method && !['GET', 'HEAD', 'OPTIONS'].includes(init.method)) {
    headers.set('X-CSRF-Token', token)
  }

  const res = await fetch(BASE + path, { ...init, headers, credentials: 'include' })

  if (res.status === 401 && retry) {
    if (!refreshing) refreshing = refreshSession().finally(() => { refreshing = null })
    if (await refreshing) return request<T>(path, init, false)
    window.location.assign('/login')
    throw new ApiFailure(401, 'UNAUTHORIZED', 'Session expired')
  }

  if (!res.ok) {
    let err: APIError = { code: 'UNKNOWN', message: `Request failed (${res.status})` }
    try {
      err = (await res.json()) as APIError
    } catch {
      // keep the fallback message
    }
    throw new ApiFailure(res.status, err.code, err.message, err.trace_id)
  }

  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

// api is the thin public surface for resource helpers.
// get/post use the shared pipeline; logout is best-effort (network failures are
// swallowed so local auth cleanup is never blocked); login uses fetch directly
// (must not attach an existing session or trigger refresh) and returns only User.
export const api = {
  get: <T>(path: string) => request<T>(path),
  post: <T>(path: string, body: unknown) =>
    request<T>(path, { method: 'POST', body: JSON.stringify(body) }),
  logout: async (): Promise<void> => {
    try {
      await request('/auth/logout', { method: 'POST' })
    } catch {
      // Network failure must not block local UI cleanup.
    }
  },
  login: async (username: string, password: string) => {
    const res = await fetch(`${BASE}/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      credentials: 'include',
      body: JSON.stringify({ username, password }),
    })
    if (!res.ok) {
      let err: APIError = { code: 'UNAUTHORIZED', message: 'Invalid username or password' }
      try {
        err = (await res.json()) as APIError
      } catch {
        // keep fallback
      }
      throw new ApiFailure(res.status, err.code, err.message, err.trace_id)
    }
    const data = (await res.json()) as LoginResponse
    return data.user
  },
}
