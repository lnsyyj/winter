import type { APIError, LoginResponse } from '../types/api'
import { config } from '../config'

const BASE = config.apiBase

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

let refreshing: Promise<boolean> | null = null

// Refresh uses the HttpOnly cookie, so JS never sees a refresh token. The
// singleton promise prevents concurrent 401s from firing parallel refreshes.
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
function csrfToken(): string {
  const prefix = location.protocol === 'https:' ? '__Host-' : ''
  const name = prefix + 'winter_csrf'
  const match = document.cookie.match(new RegExp('(^|; )' + name + '=([^;]*)'))
  return match ? decodeURIComponent(match[2]) : ''
}

// Single request pipeline: adds credentials and CSRF, retries once after a
// 401 refresh, and surfaces ApiFailure with the server trace_id for support.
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
