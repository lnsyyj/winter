// Task detail page: shows one task's params, status, attempt count and error.
//
// Data: useRequest keyed on the :id route param; the id comes from useParams and
// is passed unchanged (already URL-encoded by the resource helper). Shows loading
// state while fetching and ErrorBox with trace id on failure.
//
// Side effects: one GET /tasks/:id per id change; no local mutation.
import { Link, useParams } from 'react-router-dom'
import { taskApi } from '../api/resources'
import { ErrorBox, fmtTime, StatusBadge } from '../components/ui'
import { useRequest } from '../hooks/useRequest'
import { useI18n } from '../i18n'

export default function TaskDetailPage() {
  const { t } = useI18n()
  const { id } = useParams<{ id: string }>()
  const { data: task, error, traceId, loading } = useRequest(
    () => taskApi.get(id ?? ''),
    [id],
  )

  // 三态早退：加载中 → 加载失败(带 trace id 与返回按钮) → 无数据(null)。
  // 这样主渲染路径只处理成功态，避免层层嵌套条件。
  if (loading) return <div className="loading">{t('common.loading')}</div>
  if (error) return <><div className="page-head"><div className="page-title">{t('taskDetail.title')}</div></div><ErrorBox message={error} traceId={traceId} /><Link to="/tasks" className="btn">{t('taskDetail.back')}</Link></>
  if (!task) return null

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">{t('taskDetail.title')} · <span className="mono">{task.id}</span></div>
          <div className="page-desc">{t('taskDetail.desc')}</div>
        </div>
        <Link to="/tasks" className="btn">{t('taskDetail.back')}</Link>
      </div>

      {/* 四个指标卡：状态徽章 / 尝试次数 / 类型 / 下次重试时间 */}
      <div className="grid g4" style={{ marginBottom: 16 }}>
        <div className="card stat">
          <div className="stat-label">{t('taskDetail.status')}</div>
          <div style={{ marginTop: 8 }}><StatusBadge status={task.status} /></div>
        </div>
        <div className="card stat">
          <div className="stat-label">{t('taskDetail.attempts')}</div>
          <div className="stat-val" style={{ fontSize: 22 }}>{task.attempt_count}</div>
        </div>
        <div className="card stat">
          <div className="stat-label">{t('taskDetail.type')}</div>
          <div className="stat-val mono" style={{ fontSize: 16 }}>{task.type}</div>
        </div>
        <div className="card stat">
          <div className="stat-label">{t('taskDetail.nextRetry')}</div>
          <div className="stat-val" style={{ fontSize: 16 }}>{fmtTime(task.next_retry_at)}</div>
        </div>
      </div>

      {/* 两栏：左=基本信息表(含租约 owner 与条件显示的错误字段)，右=参数原文 */}
      <div className="grid g2">
        <div className="card">
          <div className="card-head"><div className="card-title">{t('taskDetail.basic')}</div></div>
          <div className="card-body" style={{ padding: 0 }}>
            <table>
              <tbody>
                <tr><td className="sub">{t('taskDetail.id')}</td><td className="mono">{task.id}</td></tr>
                <tr><td className="sub">cluster_id</td><td className="mono">{task.cluster_id || '—'}</td></tr>
                <tr><td className="sub">{t('taskDetail.created')}</td><td>{fmtTime(task.created_at)}</td></tr>
                <tr><td className="sub">{t('taskDetail.started')}</td><td>{fmtTime(task.started_at)}</td></tr>
                <tr><td className="sub">{t('taskDetail.finished')}</td><td>{fmtTime(task.finished_at)}</td></tr>
                <tr><td className="sub">{t('taskDetail.owner')}</td><td className="mono">{task.lease_owner || '—'}</td></tr>
                {task.error_code && <tr><td className="sub">{t('taskDetail.errorCode')}</td><td className="mono">{task.error_code}</td></tr>}
                {task.error_message && <tr><td className="sub">{t('taskDetail.errorMessage')}</td><td>{task.error_message}</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
        <div className="card">
          <div className="card-head"><div className="card-title">{t('taskDetail.params')}</div></div>
          <div className="card-body">
            <pre style={{ background: '#0f172a', color: '#94a3b8', padding: 14, borderRadius: 8, fontSize: 11, overflow: 'auto', margin: 0 }}>
              {JSON.stringify(task.params, null, 2)}
            </pre>
            <div className="sub" style={{ marginTop: 14, lineHeight: 1.8 }}>
              {t('taskDetail.workflow')}
              {t('tasks.note')}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
