import { useState } from 'react'
import { Link } from 'react-router-dom'
import { taskApi } from '../api/resources'
import type { TaskDetail } from '../types/api'
import { errorMessage, useRequest } from '../hooks/useRequest'
import { ErrorBox, fmtTime, StatusBadge } from '../components/ui'

export default function Tasks() {
  const [status, setStatus] = useState('')
  const [detail, setDetail] = useState<TaskDetail | null>(null)
  const [detailError, setDetailError] = useState('')
  const { data, loading, error, traceId, reload } = useRequest(
    () => taskApi.list({ status, size: 100 }),
    [status],
  )
  const items = data?.items ?? []

  const openDetail = (id: string) => {
    setDetailError('')
    taskApi.get(id).then(setDetail).catch((e) => setDetailError(errorMessage(e, 'Failed to load task detail')))
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">任务中心</div>
          <div className="page-desc">平台自发起 Ceph 操作的执行记录 · 写操作先切到目标集群</div>
        </div>
      </div>

      {error && <ErrorBox message={error} traceId={traceId} />}
      {detailError && <ErrorBox message={detailError} />}

      <div className="card">
        <div className="card-head">
          <div className="card-title">全部任务</div>
          <div style={{ display: 'flex', gap: 8 }}>
          <button className="btn btn-sm" onClick={reload}>刷新</button>
          <select className="select" style={{ width: 160 }} value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">全部状态</option>
            <option value="PENDING">PENDING</option>
            <option value="RETRYING">RETRYING</option>
            <option value="RUNNING">RUNNING</option>
            <option value="SUCCEEDED">SUCCEEDED</option>
            <option value="FAILED">FAILED</option>
            <option value="DEAD_LETTER">DEAD_LETTER</option>
          </select>
          </div>
        </div>
        {loading ? (
          <div className="loading">加载中…</div>
        ) : items.length === 0 ? (
          <div className="empty">没有匹配的任务</div>
        ) : (
          <table>
            <thead>
              <tr><th>任务 ID</th><th>类型</th><th>cluster_id</th><th>状态</th><th>尝试</th><th>发起时间</th><th></th></tr>
            </thead>
            <tbody>
              {items.map((t) => (
                <tr key={t.id}>
                  <td className="mono"><Link className="link" to={`/tasks/${t.id}`}>{t.id}</Link></td>
                  <td className="mono">{t.type}</td>
                  <td className="sub mono">{t.cluster_id || '—'}</td>
                  <td><StatusBadge status={t.status} /></td>
                  <td>{t.attempt_count}</td>
                  <td>{fmtTime(t.created_at)}</td>
                  <td><button className="btn btn-sm" onClick={() => openDetail(t.id)}>详情</button></td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className={`drawer-mask${detail ? ' show' : ''}`} onClick={() => setDetail(null)} />
      <div className={`drawer${detail ? ' show' : ''}`}>
        {detail && (
          <>
            <div className="drawer-head">
              <div style={{ fontWeight: 600 }}>任务详情 · {detail.id}</div>
              <button className="drawer-close" onClick={() => setDetail(null)}>×</button>
            </div>
            <div className="drawer-body">
              <div className="grid g2" style={{ gap: 10, marginBottom: 20 }}>
                <div className="card stat" style={{ boxShadow: 'none' }}>
                  <div className="stat-label">状态</div>
                  <div style={{ marginTop: 6 }}><StatusBadge status={detail.status} /></div>
                </div>
                <div className="card stat" style={{ boxShadow: 'none' }}>
                  <div className="stat-label">尝试次数</div>
                  <div className="stat-val" style={{ fontSize: 20 }}>{detail.attempt_count}</div>
                </div>
              </div>
              <div style={{ fontWeight: 600, marginBottom: 10 }}>基本信息</div>
              <table style={{ marginBottom: 20 }}>
                <tbody>
                  <tr><td className="sub">类型</td><td className="mono">{detail.type}</td></tr>
                  <tr><td className="sub">cluster_id</td><td className="mono">{detail.cluster_id || '—'}</td></tr>
                  <tr><td className="sub">创建</td><td>{fmtTime(detail.created_at)}</td></tr>
                  <tr><td className="sub">开始</td><td>{fmtTime(detail.started_at)}</td></tr>
                  <tr><td className="sub">结束</td><td>{fmtTime(detail.finished_at)}</td></tr>
                  <tr><td className="sub">下次重试</td><td>{fmtTime(detail.next_retry_at)}</td></tr>
                  {detail.error_code && <tr><td className="sub">错误码</td><td className="mono">{detail.error_code}</td></tr>}
                  {detail.error_message && <tr><td className="sub">错误</td><td>{detail.error_message}</td></tr>}
                </tbody>
              </table>
              <div style={{ fontWeight: 600, marginBottom: 10 }}>参数</div>
              <pre style={{ background: '#0f172a', color: '#94a3b8', padding: 14, borderRadius: 8, fontSize: 11, overflow: 'auto' }}>
                {JSON.stringify(detail.params, null, 2)}
              </pre>
              <div className="sub" style={{ marginTop: 14 }}>
                重试/取消属于写操作，须先切换到目标集群后在对应功能页执行。
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
