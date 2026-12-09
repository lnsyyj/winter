import type { APIError, LoginResponse, RefreshResponse } from '../types/api'
import { config } from '../config'

const BASE = config.apiBase

type Tokens = {
  access: string
  refresh: string
}

const TOKEN_KEY = 'winter.tokens'

export function loadTokens(): Tokens | null {
  try {
    const raw = localStorage.getItem(TOKEN_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as Tokens
    return parsed.access && parsed.refresh ? parsed : null
  } catch {
    return null
  }
}

export function saveTokens(t: Tokens): void {
  localStorage.setItem(TOKEN_KEY, JSON.stringify(t))
}

export function clearTokens(): void {
  localStorage.removeItem(TOKEN_KEY)
}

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

async function refreshTokens(): Promise<boolean> {
  const tokens = loadTokens()
  if (!tokens) return false
  const res = await fetch(`${BASE}/auth/refresh`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ refresh_token: tokens.refresh }),
  })
  if (!res.ok) {
    clearTokens()
    return false
  }
  const data = (await res.json()) as RefreshResponse
  // Backend rotates only the access token; keep the existing refresh token.
  saveTokens({ access: data.access_token, refresh: tokens.refresh })
  return true
}

async function logoutRequest(): Promise<void> {
  const tokens = loadTokens()
  if (!tokens) return
  try {
    await fetch(`${BASE}/auth/logout`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: tokens.refresh }),
    })
  } catch {
    // Network failure must not block local sign-out; token still expires.
  }
}

async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  const tokens = loadTokens()
  const headers = new Headers(init.headers)
  headers.set('Accept', 'application/json')
  if (init.body) headers.set('Content-Type', 'application/json')
  if (tokens?.access) headers.set('Authorization', `Bearer ${tokens.access}`)

  const res = await fetch(BASE + path, { ...init, headers })

  if (res.status === 401 && retry) {
    if (!refreshing) refreshing = refreshTokens().finally(() => { refreshing = null })
    if (await refreshing) return request<T>(path, init, false)
    clearTokens()
    window.location.assign('/login')
    throw new ApiFailure(401, 'UNAUTHORIZED', '登录已过期')
  }

  if (!res.ok) {
    let err: APIError = { code: 'UNKNOWN', message: `请求失败 (${res.status})` }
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
  logout: logoutRequest,
  login: async (username: string, password: string) => {
    const res = await fetch(`${BASE}/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: JSON.stringify({ username, password }),
    })
    if (!res.ok) {
      let err: APIError = { code: 'UNAUTHORIZED', message: '用户名或口令不正确' }
      try {
        err = (await res.json()) as APIError
      } catch {
        // keep fallback
      }
      throw new ApiFailure(res.status, err.code, err.message, err.trace_id)
    }
    const data = (await res.json()) as LoginResponse
    saveTokens({ access: data.access_token, refresh: data.refresh_token })
    return data.user
  },
}
