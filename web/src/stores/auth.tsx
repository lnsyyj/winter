// Authentication store: owns the current user and session actions.
//
// Design (ADR-34): the session lives in HttpOnly cookies, NOT in localStorage.
// On mount the store probes GET /me to learn whether the browser already has a
// valid session; `loading` stays true until that probe finishes so route guards
// never redirect a logged-in user to /login prematurely.
//
// Exposes: AuthProvider (wrap the app) and useAuth() (read state/actions).
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { authApi } from '../api/resources'
import { api } from '../api/client'
import type { User } from '../types/api'

// AuthState is the value exposed through context.
//   - user: authenticated user or null (null after failed probe / sign out).
//   - loading: true during the initial /me probe; false afterwards.
//   - signIn: performs login and updates user on success.
//   - signOut: clears the server session then the local user.
type AuthState = {
  user: User | null
  loading: boolean
  signIn: (username: string, password: string) => Promise<void>
  signOut: () => Promise<void>
}

// AuthContext holds the store value; null means "no provider above this component".
const AuthContext = createContext<AuthState | null>(null)

// AuthProvider owns auth state and runs the startup session probe.
// Props: children — the app tree that may call useAuth().
// Side effects: one GET /me request on mount; updates user/loading state.
// Note: must be mounted inside I18nProvider (its messages are localized).
export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)

  // ADR-34: probe /me once on mount — the HttpOnly cookie is sent automatically,
  // so JS never reads a token. Any failure means "not logged in".
  useEffect(() => {
    authApi
      .me()
      .then(setUser)
      .catch(() => setUser(null))
      .finally(() => setLoading(false))
  }, [])

  // signIn(username, password): delegates to api.login, which sets cookies;
  // on success stores the returned User. Throws ApiFailure on invalid credentials.
  // Side effect: network request + state update.
  const signIn = async (username: string, password: string) => {
    const u = await api.login(username, password)
    setUser(u)
  }

  // signOut(): best-effort server logout followed by local user cleanup.
  // The local user is cleared regardless of network errors (api.logout swallows them).
  const signOut = async () => {
    await api.logout()
    setUser(null)
  }

  return (
    <AuthContext.Provider value={{ user, loading, signIn, signOut }}>
      {children}
    </AuthContext.Provider>
  )
}

// useAuth reads the auth store. Throws if called outside AuthProvider so a
// missing provider fails loudly instead of silently returning null state.
// Returns: AuthState. Side effects: none.
export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
