import type { ReactNode } from 'react'
import { useAuth } from '../stores/auth'

// RANK mirrors the server's requireRole ordering (viewer < operator < admin).
// Note: this is UI-only gating — the backend still enforces permissions;
// hiding a button is never a security boundary.
const RANK: Record<string, number> = { viewer: 1, operator: 2, admin: 3 }

// canWrite reports whether a role may perform write actions (operator+).
// Parameter: role — the current user's role string (may be undefined).
// Returns: true for operator/admin; false for viewer/unknown/undefined.
// Side effects: none. Pure lookup against RANK.
export function canWrite(role: string | undefined): boolean {
  return !!role && (RANK[role] ?? 0) >= (RANK.operator ?? 2)
}

// RequireRole hides its children unless the user has operator role or higher.
// Props: children — UI that must not be shown to viewers.
// Side effects: reads auth context; renders nothing for insufficient role.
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
