import type { ReactNode } from 'react'
import { useAuth } from '../stores/auth'

const RANK: Record<string, number> = { viewer: 1, operator: 2, admin: 3 }

// Mirrors server/internal/api requireRole: viewer < operator < admin.
// Backend still enforces this; the UI only hides what the user cannot do.
export function canWrite(role: string | undefined): boolean {
  return !!role && (RANK[role] ?? 0) >= (RANK.operator ?? 2)
}

export default function RequireRole({
  children,
  fallback = null,
}: {
  children: ReactNode
  fallback?: ReactNode
}) {
  const { user } = useAuth()
  return canWrite(user?.role) ? <>{children}</> : <>{fallback}</>
}
