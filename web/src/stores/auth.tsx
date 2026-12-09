import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { authApi } from '../api/resources'
import { api, clearTokens, loadTokens } from '../api/client'
import type { User } from '../types/api'

type AuthState = {
  user: User | null
  loading: boolean
  signIn: (username: string, password: string) => Promise<void>
  signOut: () => Promise<void>
}

const AuthContext = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    if (!loadTokens()) {
      setLoading(false)
      return
    }
    authApi
      .me()
      .then(setUser)
      .catch(() => clearTokens())
      .finally(() => setLoading(false))
  }, [])

  const signIn = async (username: string, password: string) => {
    const u = await api.login(username, password)
    setUser(u)
  }

  const signOut = async () => {
    // Revoke the refresh token server-side, then clear local state regardless
    // of network outcome (backend audit still records the logout attempt).
    await api.logout()
    clearTokens()
    setUser(null)
  }

  return (
    <AuthContext.Provider value={{ user, loading, signIn, signOut }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
