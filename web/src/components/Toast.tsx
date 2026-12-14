// Toast notification store: pushes transient success/error/info messages.
//
// Design: ToastProvider renders the toast stack; useToast() returns helpers to
// enqueue messages. Body text passed in is already localized by callers.
//
// Side effects: renders a toast container; manages local state.
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react'

// ToastKind selects the visual style of a toast.
type ToastKind = 'success' | 'error' | 'info'
type ToastItem = { id: number; kind: ToastKind; message: string }

type ToastApi = {
  success: (message: string) => void
  error: (message: string) => void
  info: (message: string) => void
}

const ToastContext = createContext<ToastApi | null>(null)

// ToastProvider owns the toast list and exposes success/error/info helpers.
// Props: children — app tree that may call useToast().
// Side effects: renders toast UI; each toast auto-dismisses via timer.
export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([])

  const push = useCallback((kind: ToastKind, message: string) => {
    const id = Date.now() + Math.random()
    setItems((prev) => [...prev, { id, kind, message }])
    setTimeout(() => setItems((prev) => prev.filter((t) => t.id !== id)), 4000)
  }, [])

  const api: ToastApi = {
    success: (m) => push('success', m),
    error: (m) => push('error', m),
    info: (m) => push('info', m),
  }

  return (
    <ToastContext.Provider value={api}>
      {children}
      <div style={{ position: 'fixed', top: 68, right: 20, zIndex: 100, display: 'grid', gap: 8 }}>
        {items.map((t) => (
          <div
            key={t.id}
            className={`badge b-${t.kind === 'success' ? 'ok' : t.kind === 'error' ? 'danger' : 'info'}`}
            style={{ padding: '10px 14px', fontSize: 12, boxShadow: 'var(--shadow)' }}
          >
            {t.message}
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

// useToast returns the toast API; throws outside ToastProvider.
// Returns: ToastApi with success/error/info(message) helpers.
// Side effects: none.
export function useToast(): ToastApi {
  const ctx = useContext(ToastContext)
  if (!ctx) throw new Error('useToast must be used within ToastProvider')
  return ctx
}
