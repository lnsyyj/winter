import type { ReactNode } from 'react'
import { useI18n } from '../i18n'

export function Badge({ kind, children }: { kind: 'ok' | 'warn' | 'danger' | 'info' | 'gray'; children: ReactNode }) {
  return <span className={`badge b-${kind}`}>{children}</span>
}

export function Bar({ value }: { value: number }) {
  const kind = value >= 90 ? 'danger' : value >= 85 ? 'warn' : ''
  return (
    <div className={`bar ${kind}`} title={`${value}%`}>
      <i style={{ width: `${Math.min(100, Math.max(0, value))}%` }} />
    </div>
  )
}

export function HealthBadge({ health }: { health: string }) {
  const { t } = useI18n()
  if (health === 'HEALTH_OK') return <Badge kind="ok">HEALTH_OK</Badge>
  if (health === 'HEALTH_WARN') return <Badge kind="warn">HEALTH_WARN</Badge>
  if (health === 'HEALTH_ERR') return <Badge kind="danger">HEALTH_ERR</Badge>
  return <Badge kind="gray">{health || t('common.unknown')}</Badge>
}

export function StatusBadge({ status }: { status: string }) {
  const map: Record<string, 'ok' | 'warn' | 'danger' | 'info' | 'gray'> = {
    PENDING: 'gray', RUNNING: 'info', RETRYING: 'warn', SUCCEEDED: 'ok',
    FAILED: 'danger', CANCELED: 'gray', DEAD_LETTER: 'danger',
  }
  return <Badge kind={map[status] ?? 'gray'}>{status}</Badge>
}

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

export function fmtTime(v: string | null): string {
  if (!v) return '—'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  return d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
}
