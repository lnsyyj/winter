// Cluster store: owns the cluster list and the user's currently selected cluster.
//
// Purpose: one shared source of truth for "which cluster am I looking at",
// read by the layout selector and pages. The selection is persisted in
// localStorage so a reload keeps context; if the persisted cluster no longer
// exists in the fetched list, currentCluster falls back to null ("all").
//
// Side effects: GET /clusters on mount; reads/writes localStorage.
import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { clusterApi } from '../api/resources'
import type { Cluster } from '../types/api'

// ClusterState is the context value.
//   - clusters: fetched list (up to 100, ordered by server).
//   - currentClusterId: selected id ('' means "all clusters").
//   - currentCluster: resolved object or null when id is empty/stale.
//   - setCurrentClusterId: updates selection and persists/removes localStorage.
//   - loading: true until the initial fetch settles.
type ClusterState = {
  clusters: Cluster[]
  currentClusterId: string
  currentCluster: Cluster | null
  setCurrentClusterId: (id: string) => void
  loading: boolean
}

const ClusterContext = createContext<ClusterState | null>(null)

// STORAGE_KEY is the localStorage key for the persisted selection.
// Note: this is a UI preference, not a secret — never store tokens here.
const STORAGE_KEY = 'winter.currentCluster' 

// ClusterProvider owns cluster state and loads the list on mount.
// Props: children — app tree that may call useCluster().
// Side effects: one GET /clusters?size=100 request; localStorage persistence.
export function ClusterProvider({ children }: { children: ReactNode }) {
  const [clusters, setClusters] = useState<Cluster[]>([])
  const [currentClusterId, setId] = useState<string>(() => localStorage.getItem(STORAGE_KEY) ?? '')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    clusterApi
      .list({ size: 100 })
      .then((p) => setClusters(p.items))
      .finally(() => setLoading(false))
  }, [])

  // setCurrentClusterId(id): updates selection; a non-empty id is persisted,
  // an empty id removes the key (meaning "show all clusters").
  // Side effects: state update + localStorage write/remove.
  const setCurrentClusterId = (id: string) => {
    setId(id)
    if (id) localStorage.setItem(STORAGE_KEY, id)
    else localStorage.removeItem(STORAGE_KEY)
  }

  // If a persisted cluster was deleted, fall back to "all".
  const currentCluster = clusters.find((c) => c.id === currentClusterId) ?? null

  return (
    <ClusterContext.Provider value={{
      clusters, currentClusterId, currentCluster, setCurrentClusterId, loading,
    }}>
      {children}
    </ClusterContext.Provider>
  )
}

// useCluster reads the cluster store; throws outside ClusterProvider.
// Returns: ClusterState. Side effects: none.
export function useCluster(): ClusterState {
  const ctx = useContext(ClusterContext)
  if (!ctx) throw new Error('useCluster must be used within ClusterProvider')
  return ctx
}
