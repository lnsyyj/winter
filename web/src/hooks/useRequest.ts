import { useCallback, useEffect, useRef, useState, type DependencyList } from 'react'
import { ApiFailure } from '../api/client'

export function errorMessage(err: unknown, fallback = '未知错误'): string {
  if (err instanceof ApiFailure) return err.message
  if (err instanceof Error) return err.message
  return fallback
}

type RequestState<T> = {
  data: T | null
  loading: boolean
  error: string
  reload: () => void
  setData: (value: T) => void
}

// The async-request shape every read page needs. `deps` controls re-fetching;
// callers must pass stable primitive values, not inline objects.
export function useRequest<T>(
  fetcher: () => Promise<T>,
  deps: DependencyList,
): RequestState<T> {
  const [data, setData] = useState<T | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [nonce, setNonce] = useState(0)
  const fetcherRef = useRef(fetcher)
  fetcherRef.current = fetcher

  useEffect(() => {
    let cancelled = false
    setLoading(true)
    setError('')
    fetcherRef
      .current()
      .then((value) => {
        if (!cancelled) setData(value)
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(errorMessage(err))
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => { cancelled = true }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, nonce])

  const reload = useCallback(() => setNonce((n) => n + 1), [])
  return { data, loading, error, reload, setData }
}
