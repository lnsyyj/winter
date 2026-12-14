// Fleet page: browsable cluster list with polling-friendly reload.
//
// Data: useRequest fetches the cluster page from the API; exposes reload() so
// the user (or a timed refresh) can re-fetch without remounting. Reads the
// cluster store only for the current selection; server remains the data source.
//
// Side effects: GET /clusters on mount and on reload; renders badges per health.
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { clusterApi } from '../api/resources'
import { ErrorBox, fmtTime, HealthBadge } from '../components/ui'
import { useRequest } from '../hooks/useRequest'
import RequireRole from '../components/RequireRole'
import { useI18n } from '../i18n'

export default function Fleet() {
  const { t } = useI18n()
  const [capability, setCapability] = useState('')
  const [health, setHealth] = useState('')
  const { data, loading, error, traceId, reload } = useRequest(
    () => clusterApi.list({ capability, health, size: 100 }),
    [capability, health],
  )
  const items = data?.items ?? []

  const ok = items.filter((c) => c.health === 'HEALTH_OK').length
  const warn = items.filter((c) => c.health === 'HEALTH_WARN').length
  const err = items.filter((c) => c.health === 'HEALTH_ERR').length

  // Render: heading with refresh/new buttons, error box, 4 summary cards,
  // then a filterable table. Filters change deps -> automatic re-fetch.
  return (
    <div>
      {/* 页头：刷新按钮(new) 与新建集群入口(受 RequireRole 保护，viewer 看不到) */}
      <div className="page-head">
        <div>
          <div className="page-title">{t('fleet.title')}</div>
          <div className="page-desc">{t('fleet.desc')}</div>
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <button className="btn" onClick={reload}>{t('common.refresh')}</button>
          <RequireRole><Link to="/clusters/new" className="btn btn-primary">{t('nav.newCluster')}</Link></RequireRole>
        </div>
      </div>

      {/* 失败态：统一错误框，成功时不渲染 */}
      {error && <ErrorBox message={error} traceId={traceId} />}

      {/* 概览四卡：总数 / 健康分布(OK/WARN/ERR) / capability 种类数 / 漂移数，均由当前页数据即时派生 */}
      <div className="grid g4" style={{ marginBottom: 16 }}>
        <div className="card stat">
          <div className="stat-label">{t('fleet.total')}</div>
          <div className="stat-val">{items.length}</div>
          <div className="stat-foot">{t('fleet.totalFoot')}</div>
        </div>
        <div className="card stat">
          <div className="stat-label">{t('fleet.health')}</div>
          <div className="stat-val" style={{ color: 'var(--ok)' }}>{ok} <span style={{ fontSize: 14, color: 'var(--muted)' }}>OK</span></div>
          <div className="stat-foot"><span style={{ color: 'var(--warn)' }}>{warn} WARN</span> · <span style={{ color: 'var(--danger)' }}>{err} ERR</span></div>
        </div>
        <div className="card stat">
          <div className="stat-label">{t('fleet.capability')}</div>
          <div className="stat-val" style={{ fontSize: 18 }}>{new Set(items.map((c) => c.capability)).size}</div>
          <div className="stat-foot">RBD / RGW / CephFS</div>
        </div>
        <div className="card stat">
          <div className="stat-label">{t('fleet.drift')}</div>
          <div className="stat-val" style={{ fontSize: 18 }}>{items.filter((c) => c.drift_state !== 'ok').length}</div>
          <div className="stat-foot">{t('fleet.driftFoot')}</div>
        </div>
      </div>

      {/* 主表卡片：表头含 capability/health 两个过滤下拉框 */}
      <div className="card">
        <div className="card-head">
          <div className="card-title">{t('fleet.title')}</div>
          <div style={{ display: 'flex', gap: 8 }}>
            {/* capability 过滤：空值表示全部；变更触发重新请求 */}
            <select className="select" style={{ width: 150 }} value={capability} onChange={(e) => setCapability(e.target.value)}>
              <option value="">{t('fleet.allCapability')}</option>
              <option value="RBD">{t('fleet.cap.rbd')}</option>
              <option value="RGW">{t('fleet.cap.rgw')}</option>
              <option value="CephFS">{t('fleet.cap.cephfs')}</option>
            </select>
            {/* health 过滤：HEALTH_OK/WARN/ERR；与 capability 组合生效 */}
            <select className="select" style={{ width: 150 }} value={health} onChange={(e) => setHealth(e.target.value)}>
              <option value="">{t('fleet.allHealth')}</option>
              <option value="HEALTH_OK">HEALTH_OK</option>
              <option value="HEALTH_WARN">HEALTH_WARN</option>
              <option value="HEALTH_ERR">HEALTH_ERR</option>
            </select>
          </div>
        </div>
        {/* 三态渲染：加载中 → 空列表 → 数据表。空态用独立文案而非空白 */}
        {loading ? (
          <div className="loading">{t('common.loading')}</div>
        ) : items.length === 0 ? (
          <div className="empty">{t('fleet.empty')}</div>
        ) : (
          <table>
            <thead>
              <tr><th>{t('fleet.col.name')}</th><th>{t('fleet.col.fsid')}</th><th>{t('fleet.col.capability')}</th><th>{t('fleet.col.health')}</th><th>{t('fleet.col.version')}</th><th>{t('fleet.col.drift')}</th><th>{t('fleet.col.lastSync')}</th></tr>
            </thead>
            <tbody>
              {/* 每行一个集群：ID 用等宽小字附在名称下；健康/漂移用 Badge，
                  最后同步时间经 fmtTime 格式化（NULL → '—'）。 */}
              {items.map((c) => (
                <tr key={c.id}>
                  <td><b>{c.name}</b><div className="sub mono">{c.id}</div></td>
                  <td className="mono">{c.fsid || '—'}</td>
                  <td><span className="badge b-info">{c.capability}</span></td>
                  <td><HealthBadge health={c.health} /></td>
                  <td>{c.ceph_version || '—'}</td>
                  <td>{c.drift_state === 'ok' ? <span className="badge b-ok">{t('fleet.inSync')}</span> : <span className="badge b-warn">{c.drift_state}</span>}</td>
                  <td>{fmtTime(c.last_sync_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  )
}
