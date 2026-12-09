import { api } from './client'
import type {
  Cluster, ClusterCreateReq, Page, QueueStats, Task, TaskDetail, User, WriteResult,
} from '../types/api'

export const authApi = {
  me: () => api.get<User>('/me'),
}

export const clusterApi = {
  list: (params: { capability?: string; health?: string; page?: number; size?: number } = {}) => {
    const q = new URLSearchParams()
    if (params.capability) q.set('capability', params.capability)
    if (params.health) q.set('health', params.health)
    if (params.page) q.set('page', String(params.page))
    if (params.size) q.set('size', String(params.size))
    const suffix = q.toString() ? `?${q}` : ''
    return api.get<Page<Cluster>>(`/clusters${suffix}`)
  },
  create: (req: ClusterCreateReq) => api.post<WriteResult>('/clusters', req),
}

export const taskApi = {
  list: (params: { status?: string; page?: number; size?: number } = {}) => {
    const q = new URLSearchParams()
    if (params.status) q.set('status', params.status)
    if (params.page) q.set('page', String(params.page))
    if (params.size) q.set('size', String(params.size))
    const suffix = q.toString() ? `?${q}` : ''
    return api.get<Page<Task>>(`/tasks${suffix}`)
  },
  get: (id: string) => api.get<TaskDetail>(`/tasks/${encodeURIComponent(id)}`),
}

export const systemApi = {
  queue: () => api.get<QueueStats>('/system/queue'),
}
