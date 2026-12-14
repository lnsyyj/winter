import { useCallback, useEffect, useRef, useState, type DependencyList } from 'react'
import { ApiFailure } from '../api/client'

// errorMessage converts an unknown thrown value into a human-readable string.
//
// Parameters:
//   - err: the caught value (ApiFailure, Error, or anything).
//   - fallback: text returned when err carries no recognizable message.
//
// Returns: ApiFailure.message for API errors, Error.message for normal errors,
//   otherwise the fallback.
// Side effects: none. Pure function.
export function errorMessage(err: unknown, fallback = 'Unknown error'): string {
  if (err instanceof ApiFailure) return err.message
  if (err instanceof Error) return err.message
  return fallback
}

// RequestState is the uniform shape returned by useRequest.
//   - data: last successful result, or null before the first success.
//   - loading: true while a request is in flight (including reloads).
//   - error: localized/raw error message, empty when the last request succeeded.
//   - traceId: audit trace id from the failed response, for support lookups.
//   - reload: increments an internal nonce to trigger a re-fetch.
//   - setData: lets callers optimistically update data without a network call.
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
// useRequest runs an async fetcher and exposes loading/error/data state.
//
// Parameters:
//   - fetcher: () => Promise<T>; stored in a ref so identity changes do not
//     retrigger the effect — only `deps` and reload() do.
//   - deps: fixed-length array of primitive values controlling re-fetching.
//     IMPORTANT: it is spread into useEffect's dependency list, so a changing
//     length triggers a React warning and stale fetches. Never pass inline objects.
//
// Returns: RequestState<T> (see above).
//
// Key behaviour: each effect run sets up a `cancelled` flag; the cleanup flips
// it so a late resolve/reject from a superseded request cannot overwrite state
// (avoids race conditions). `nonce` powers reload() without changing deps.
//
// Side effects: starts a network request per deps change; manages local state.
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
