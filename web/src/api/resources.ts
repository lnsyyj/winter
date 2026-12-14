// Typed API resource helpers.
//
// Purpose: centralize endpoint paths, query-parameter encoding and response
// types so pages never build URLs by hand. Every function returns a Promise
// resolving to the typed body; errors are thrown as ApiFailure by api.client.
//
// Side effects: network requests only (no local state mutation).
// Note: ids are passed through encodeURIComponent to avoid path injection.
import { api } from './client'
import type {
  Cluster, ClusterCreateReq, Page, QueueStats, Task, TaskDetail, User, WriteResult,
} from '../types/api'

// authApi: current-user lookup used by the auth store on startup.
// me() -> GET /me, returns the authenticated user's identity.
export const authApi = {
  me: () => api.get<User>('/me'),
}

// clusterApi: cluster list/create endpoints.
// list(params): GET /clusters with optional capability/health/page/size filters;
//   params are encoded via URLSearchParams so special characters are safe.
// create(req): POST /clusters; returns a WriteResult (task_id + status, 202 accepted).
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

// taskApi: task list/detail endpoints.
// list(params): GET /tasks with optional status/page/size filters.
// get(id): GET /tasks/:id; the id is URL-encoded before interpolation.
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

// systemApi: operational metrics endpoints.
// queue(): GET /system/queue -> QueueStats (pending/running/dead_letter/oldest age).
export const systemApi = {
  queue: () => api.get<QueueStats>('/system/queue'),
}
