import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { clusterApi } from '../api/resources'
import type { Cluster } from '../types/api'
import { ApiFailure } from '../api/client'
import { ErrorBox, fmtTime, HealthBadge } from '../components/ui'

export default function Fleet() {
  const [items, setItems] = useState<Cluster[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [capability, setCapability] = useState('')
  const [health, setHealth] = useState('')

  useEffect(() => {
    setLoading(true)
    setError('')
    clusterApi
      .list({ capability, health, size: 100 })
      .then((p) => setItems(p.items))
      .catch((e) => setError(e instanceof ApiFailure ? e.message : '未知错误'))
      .finally(() => setLoading(false))
  }, [capability, health])

  const ok = items.filter((c) => c.health === 'HEALTH_OK').length
  const warn = items.filter((c) => c.health === 'HEALTH_WARN').length
  const err = items.filter((c) => c.health === 'HEALTH_ERR').length

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">集群状态总览</div>
          <div className="page-desc">全部 Ceph 集群一屏可见 · 数据来自后端 API</div>
        </div>
        <Link to="/clusters/new" className="btn btn-primary">＋ 新建集群</Link>
      </div>

      {error && <ErrorBox message={error} />}

      <div className="grid g4" style={{ marginBottom: 16 }}>
        <div className="card stat">
          <div className="stat-label">集群总数</div>
          <div className="stat-val">{items.length}</div>
          <div className="stat-foot">全部已纳管集群</div>
        </div>
        <div className="card stat">
          <div className="stat-label">健康分布</div>
          <div className="stat-val" style={{ color: 'var(--ok)' }}>{ok} <span style={{ fontSize: 14, color: 'var(--muted)' }}>OK</span></div>
          <div className="stat-foot"><span style={{ color: 'var(--warn)' }}>{warn} WARN</span> · <span style={{ color: 'var(--danger)' }}>{err} ERR</span></div>
        </div>
        <div className="card stat">
          <div className="stat-label">Ceph 能力</div>
          <div className="stat-val" style={{ fontSize: 18 }}>{new Set(items.map((c) => c.capability)).size}</div>
          <div className="stat-foot">RBD / RGW / CephFS</div>
        </div>
        <div className="card stat">
          <div className="stat-label">状态漂移</div>
          <div className="stat-val" style={{ fontSize: 18 }}>{items.filter((c) => c.drift_state !== 'in_sync').length}</div>
          <div className="stat-foot">与 Ceph 实际状态不一致</div>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <div className="card-title">全部集群状态</div>
          <div style={{ display: 'flex', gap: 8 }}>
            <select className="select" style={{ width: 150 }} value={capability} onChange={(e) => setCapability(e.target.value)}>
              <option value="">全部能力</option>
              <option value="RBD">RBD（块）</option>
              <option value="RGW">RGW（对象）</option>
              <option value="CephFS">CephFS（文件）</option>
            </select>
            <select className="select" style={{ width: 150 }} value={health} onChange={(e) => setHealth(e.target.value)}>
              <option value="">全部健康</option>
              <option value="HEALTH_OK">HEALTH_OK</option>
              <option value="HEALTH_WARN">HEALTH_WARN</option>
              <option value="HEALTH_ERR">HEALTH_ERR</option>
            </select>
          </div>
        </div>
        {loading ? (
          <div className="loading">加载中…</div>
        ) : items.length === 0 ? (
          <div className="empty">没有匹配的集群</div>
        ) : (
          <table>
            <thead>
              <tr><th>集群名</th><th>FSID</th><th>Ceph 能力</th><th>健康</th><th>版本</th><th>状态漂移</th><th>最近同步</th></tr>
            </thead>
            <tbody>
              {items.map((c) => (
                <tr key={c.id}>
                  <td><b>{c.name}</b><div className="sub mono">{c.id}</div></td>
                  <td className="mono">{c.fsid || '—'}</td>
                  <td><span className="badge b-info">{c.capability}</span></td>
                  <td><HealthBadge health={c.health} /></td>
                  <td>{c.ceph_version || '—'}</td>
                  <td>{c.drift_state === 'in_sync' ? <span className="badge b-ok">一致</span> : <span className="badge b-warn">{c.drift_state}</span>}</td>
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
