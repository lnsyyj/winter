import { useCallback, useEffect, useRef, useState, type DependencyList } from 'react'
import { ApiFailure } from '../api/client'

export function errorMessage(err: unknown, fallback = 'Unknown error'): string {
  if (err instanceof ApiFailure) return err.message
  if (err instanceof Error) return err.message
  return fallback
}

type RequestState<T> = {
  data: T | null
  loading: boolean
  error: string
  traceId: string
  reload: () => void
  setData: (value: T) => void
}

// The async-request shape every read page needs. `deps` controls re-fetching;
// callers must pass stable primitive values, not inline objects.
// IMPORTANT: deps must be a FIXED-LENGTH array. It is spread into useEffect's
// dependency list; a changing length triggers a React warning and stale fetches.
export function useRequest<T>(
  fetcher: () => Promise<T>,
  deps: DependencyList,
): RequestState<T> {
  const [data, setData] = useState<T | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [traceId, setTraceId] = useState('')
  const [nonce, setNonce] = useState(0)
  const fetcherRef = useRef(fetcher)
  fetcherRef.current = fetcher

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    setTraceId('')
    fetcherRef
      .current()
      .then((value) => {
        if (!cancelled) setData(value)
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(errorMessage(err))
          setTraceId(err instanceof ApiFailure ? err.traceId ?? '' : '')
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => { cancelled = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, nonce])

  const reload = useCallback(() => setNonce((n) => n + 1), [])
  return { data, loading, error, traceId, reload, setData }
}
