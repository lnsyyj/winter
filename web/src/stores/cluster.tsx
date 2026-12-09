import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { clusterApi } from '../api/resources'
import type { Cluster } from '../types/api'

type ClusterState = {
  clusters: Cluster[]
  currentClusterId: string
  currentCluster: Cluster | null
  setCurrentClusterId: (id: string) => void
  loading: boolean
}

const ClusterContext = createContext<ClusterState | null>(null)

const STORAGE_KEY = 'winter.currentCluster'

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

export function useCluster(): ClusterState {
  const ctx = useContext(ClusterContext)
  if (!ctx) throw new Error('useCluster must be used within ClusterProvider')
  return ctx
}
