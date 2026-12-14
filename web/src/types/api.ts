// Types mirror server/internal/api response structs and Go json tags.
// Purpose: one canonical place for wire types so pages and helpers agree on shapes.
// Keep names aligned with Go json tags; do not invent fields the backend never
// returns. When Go renames a tag, update it here in the same change.
// Side effects: none — TypeScript interfaces are erased at build time.

export interface User {
  id: string
  username: string
  role: string
}

export interface LoginResponse {
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
  user: User
}

// Refresh rotates only the access token; the refresh token stays valid until
// logout or expiry. Do not expect refresh_token here.
export interface RefreshResponse {
  access_token: string
  token_type: string
  expires_in: number
}

export interface APIError {
  code: string
  message: string
  trace_id?: string
  details?: unknown
}

export interface Page<T> {
  items: T[]
  total: number
  page: number
  size: number
}

export interface Cluster {
  id: string
  name: string
  fsid: string
  az_id: string
  capability: string
  ceph_version: string
  health: string
  drift_state: string
  created_at: string
  last_sync_at: string | null
}

// Values must match the SQL CHECK in 0001_business.sql and ADR-25.
// RETRYING is a transient step state: the task itself stays RUNNING, but the
// status column may carry RETRYING during backoff (see queue.Stats).
export type TaskStatus = 'PENDING' | 'RUNNING' | 'RETRYING' | 'SUCCEEDED' | 'FAILED' | 'CANCELED' | 'DEAD_LETTER'

export interface Task {
  id: string
  type: string
  cluster_id: string
  status: TaskStatus
  attempt_count: number
  error_code?: string
  created_at: string
  started_at: string | null
  finished_at: string | null
}

export interface TaskDetail extends Task {
  params: unknown
  error_message?: string
  lease_owner?: string
  next_retry_at: string
}

export interface QueueStats {
  depth: number
  oldest_task_age_seconds: number
}

// Backend capability means management mode, not Ceph storage type.
export type ClusterCapability = 'managed' | 'limited'

export interface ClusterCreateReq {
  name: string
  capability: ClusterCapability
  fsid?: string
  az_id?: string
  params?: Record<string, unknown>
}

// All write endpoints return 202 + task_id (async work order, ADR-36).
export interface WriteResult {
  task_id: string
  status: string
}
