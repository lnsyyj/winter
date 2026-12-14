// Tasks page: paginated task list with status filter and manual refresh.
//
// Data: useRequest keyed on page/status filters; changing a filter changes deps
// and triggers a re-fetch. reload() re-runs the current query. Error paths show
// the server trace id for support lookups.
//
// Side effects: GET /tasks on mount/filter change/reload; navigation to task detail.
import { useState } from 'react'
import { Link } from 'react-router-dom'
import { taskApi } from '../api/resources'
import type { TaskDetail } from '../types/api'
import { errorMessage, useRequest } from '../hooks/useRequest'
import { ErrorBox, fmtTime, StatusBadge } from '../components/ui'
import { useI18n } from '../i18n'

export default function Tasks() {
  const { t: tr } = useI18n()
  const [status, setStatus] = useState('')
  const [detail, setDetail] = useState<TaskDetail | null>(null)
  const [detailError, setDetailError] = useState('')
  const { data, loading, error, traceId, reload } = useRequest(
    () => taskApi.list({ status, size: 100 }),
    [status],
  )
  const items = data?.items ?? []

  // openDetail(id): fetches the task detail on demand (drawer, not a route).
  // Clears any previous drawer error, then loads GET /tasks/:id; on failure
  // stores a localized error message via errorMessage().
  // Side effect: one GET request; updates detail/detailError state.
  const openDetail = (id: string) => {
    setDetailError('')
    taskApi.get(id).then(setDetail).catch((e) => setDetailError(errorMessage(e, tr('tasks.detailLoadFailed'))))
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">{tr('tasks.title')}</div>
          <div className="page-desc">{tr('tasks.desc')}</div>
        </div>
      </div>

      {/* 两种错误：列表加载失败(带 trace id) 与 抽屉详情加载失败(无 trace id) */}
      {error && <ErrorBox message={error} traceId={traceId} />}
      {detailError && <ErrorBox message={detailError} />}

      <div className="card">
        <div className="card-head">
          <div className="card-title">{tr('tasks.all')}</div>
          <div style={{ display: 'flex', gap: 8 }}>
          {/* 刷新按钮：reload() 递增 nonce 重新拉取当前 status 过滤下的列表 */}
          <button className="btn btn-sm" onClick={reload}>{tr('common.refresh')}</button>
          {/* 状态过滤：变更即改 deps 触发重新请求；空值为全部 */}
          <select className="select" style={{ width: 160 }} value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">{tr('tasks.allStatus')}</option>
            <option value="PENDING">PENDING</option>
            <option value="RETRYING">RETRYING</option>
            <option value="RUNNING">RUNNING</option>
            <option value="SUCCEEDED">SUCCEEDED</option>
            <option value="FAILED">FAILED</option>
            <option value="DEAD_LETTER">DEAD_LETTER</option>
          </select>
          </div>
        </div>
        {/* 列表三态：加载中 → 空态 → 数据表 */}
        {loading ? (
          <div className="loading">{tr('common.loading')}</div>
        ) : items.length === 0 ? (
          <div className="empty">{tr('tasks.empty')}</div>
        ) : (
          <table>
            <thead>
              <tr><th>{tr('tasks.col.id')}</th><th>{tr('tasks.col.type')}</th><th>{tr('tasks.col.cluster')}</th><th>{tr('tasks.col.status')}</th><th>{tr('tasks.col.attempt')}</th><th>{tr('tasks.col.created')}</th><th></th></tr>
            </thead>
            <tbody>
              {/* 每行：ID 可点进独立详情页；末列按钮则在同一页打开抽屉详情 */}
              {items.map((t) => (
                <tr key={t.id}>
                  <td className="mono"><Link className="link" to={`/tasks/${t.id}`}>{t.id}</Link></td>
                  <td className="mono">{t.type}</td>
                  <td className="sub mono">{t.cluster_id || '—'}</td>
                  <td><StatusBadge status={t.status} /></td>
                  <td>{t.attempt_count}</td>
                  <td>{fmtTime(t.created_at)}</td>
                  <td><button className="btn btn-sm" onClick={() => openDetail(t.id)}>{tr('tasks.detail')}</button></td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {/* 抽屉：detail 非空时显示遮罩与面板；点遮罩关闭。面板内容见下方 detail && (...) */}
      <div className={`drawer-mask${detail ? ' show' : ''}`} onClick={() => setDetail(null)} />
      <div className={`drawer${detail ? ' show' : ''}`}>
        {detail && (
          <>
            {/* 抽屉头：标题含任务 ID，右侧 × 关闭按钮 */}
            <div className="drawer-head">
              <div style={{ fontWeight: 600 }}>{tr('tasks.detailTitle', { id: detail.id })}</div>
              <button className="drawer-close" onClick={() => setDetail(null)}>×</button>
            </div>
            <div className="drawer-body">
              {/* 抽屉概览：状态徽章与尝试次数两个小卡 */}
              <div className="grid g2" style={{ gap: 10, marginBottom: 20 }}>
                <div className="card stat" style={{ boxShadow: 'none' }}>
                  <div className="stat-label">{tr('taskDetail.status')}</div>
                  <div style={{ marginTop: 6 }}><StatusBadge status={detail.status} /></div>
                </div>
                <div className="card stat" style={{ boxShadow: 'none' }}>
                  <div className="stat-label">{tr('taskDetail.attempts')}</div>
                  <div className="stat-val" style={{ fontSize: 20 }}>{detail.attempt_count}</div>
                </div>
              </div>
              {/* 基本信息表：时间字段经 fmtTime 格式化；错误码/消息仅在非空时显示 */}
              <div style={{ fontWeight: 600, marginBottom: 10 }}>{tr('taskDetail.basic')}</div>
              <table style={{ marginBottom: 20 }}>
                <tbody>
                  <tr><td className="sub">{tr('tasks.col.type')}</td><td className="mono">{detail.type}</td></tr>
                  <tr><td className="sub">cluster_id</td><td className="mono">{detail.cluster_id || '—'}</td></tr>
                  <tr><td className="sub">{tr('taskDetail.created')}</td><td>{fmtTime(detail.created_at)}</td></tr>
                  <tr><td className="sub">{tr('taskDetail.started')}</td><td>{fmtTime(detail.started_at)}</td></tr>
                  <tr><td className="sub">{tr('taskDetail.finished')}</td><td>{fmtTime(detail.finished_at)}</td></tr>
                  <tr><td className="sub">{tr('taskDetail.nextRetry')}</td><td>{fmtTime(detail.next_retry_at)}</td></tr>
                  {detail.error_code && <tr><td className="sub">{tr('taskDetail.errorCode')}</td><td className="mono">{detail.error_code}</td></tr>}
                  {detail.error_message && <tr><td className="sub">{tr('taskDetail.errorMessage')}</td><td>{detail.error_message}</td></tr>}
                </tbody>
              </table>
              {/* 参数原文：JSON.stringify 缩进展示，保留后端原始结构供排障 */}
              <div style={{ fontWeight: 600, marginBottom: 10 }}>{tr('taskDetail.params')}</div>
              <pre style={{ background: '#0f172a', color: '#94a3b8', padding: 14, borderRadius: 8, fontSize: 11, overflow: 'auto' }}>
                {JSON.stringify(detail.params, null, 2)}
              </pre>
              <div className="sub" style={{ marginTop: 14 }}>
                {tr('tasks.note')}
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  )
}
