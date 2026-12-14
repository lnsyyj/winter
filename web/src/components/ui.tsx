// Small presentational components shared across pages: badges, bars, error boxes.
//
// All are pure render helpers (no data fetching); HealthBadge/StatusBadge map
// backend enum strings to visual styles so pages don't duplicate that logic.
//
// Side effects: none, except ErrorBox's copy-to-clipboard on explicit click.
import type { ReactNode } from 'react'
import { useI18n } from '../i18n'

// Badge renders a colored label. Props: kind (style variant), children (label).
// Returns: styled span. Side effects: none.
export function Badge({ kind, children }: { kind: 'ok' | 'warn' | 'danger' | 'info' | 'gray'; children: ReactNode }) {
  return <span className={`badge b-${kind}`}>{children}</span>
}

// Bar renders a progress bar for a percentage value.
// Props: value (0-100; values outside are clamped for display only).
// Style: >=90 danger, >=85 warn. Returns: div with title tooltip.
// Side effects: none. Note: the raw value is shown in the tooltip, not the clamped one.
export function Bar({ value }: { value: number }) {
  const kind = value >= 90 ? 'danger' : value >= 85 ? 'warn' : ''
  return (
    <div className={`bar ${kind}`} title={`${value}%`}>
      <i style={{ width: `${Math.min(100, Math.max(0, value))}%` }} />
    </div>
  )
}

// HealthBadge maps a Ceph HEALTH_* string to a colored Badge.
// Props: health (backend health value). HEALTH_OK/WARN/ERR get semantic colors;
//   anything else (including empty) shows gray with a localized "unknown" label.
// Side effects: none. Returns: Badge element.
export function HealthBadge({ health }: { health: string }) {
  const { t } = useI18n()
  if (health === 'HEALTH_OK') return <Badge kind="ok">HEALTH_OK</Badge>
  if (health === 'HEALTH_WARN') return <Badge kind="warn">HEALTH_WARN</Badge>
  if (health === 'HEALTH_ERR') return <Badge kind="danger">HEALTH_ERR</Badge>
  return <Badge kind="gray">{health || t('common.unknown')}</Badge>
}

// StatusBadge maps a task status to a colored Badge.
// Props: status (PENDING/RUNNING/RETRYING/SUCCEEDED/FAILED/CANCELED/DEAD_LETTER).
//   Unknown values fall back to gray rather than throwing.
// Side effects: none. Returns: Badge element.
export function StatusBadge({ status }: { status: string }) {
  const map: Record<string, 'ok' | 'warn' | 'danger' | 'info' | 'gray'> = {
    PENDING: 'gray', RUNNING: 'info', RETRYING: 'warn', SUCCEEDED: 'ok',
    FAILED: 'danger', CANCELED: 'gray', DEAD_LETTER: 'danger',
  }
  return <Badge kind={map[status] ?? 'gray'}>{status}</Badge>
}

// ErrorBox renders a load-failure message plus an optional audit trace id.
// Props: message (server error text), traceId (optional; when present it is
//   clickable and copied to the clipboard for support lookups).
// Side effects: clipboard write on explicit click only. Returns: div.
export function ErrorBox({ message, traceId }: { message: string; traceId?: string }) {
  const { t } = useI18n()
  const copy = () => {
    if (traceId) void navigator.clipboard?.writeText(traceId)
  }
  return (
    <div className="error-box">
      <div>{t('common.loadFailed')}{message}</div>
      {traceId && (
        <div style={{ marginTop: 8, fontSize: 11, opacity: .85 }}>
          Trace ID:{' '}
          <code
            className="mono"
            onClick={copy}
            title={t('common.copy')}
            style={{ cursor: 'pointer', borderBottom: '1px dotted currentColor' }}
          >
            {traceId}
          </code>
          <span style={{ marginLeft: 8 }}>{t('common.copyTrace')}</span>
        </div>
      )}
    </div>
  )
}

// fmtTime formats an ISO timestamp for compact display.
// Parameter: v (ISO string or null). Returns: '—' for null, the original string
//   when invalid, otherwise a zh-CN localized MM/DD HH:mm form (fixed locale by design).
// Side effects: none.
export function fmtTime(v: string | null): string {
  if (!v) return '—'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  return d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}
