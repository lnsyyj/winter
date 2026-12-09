import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { taskApi } from '../api/resources'
import { ApiFailure } from '../api/client'
import type { TaskDetail } from '../types/api'
import { ErrorBox, fmtTime, StatusBadge } from '../components/ui'

export default function TaskDetailPage() {
  const { id } = useParams<{ id: string }>()
  const [task, setTask] = useState<TaskDetail | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    if (!id) return
    setLoading(true)
    setError('')
    taskApi
      .get(id)
      .then(setTask)
      .catch((e) => setError(e instanceof ApiFailure ? e.message : '详情加载失败'))
      .finally(() => setLoading(false))
  }, [id])

  if (loading) return <div className="loading">加载中…</div>
  if (error) return <><div className="page-head"><div className="page-title">任务详情</div></div><ErrorBox message={error} /><Link to="/tasks" className="btn">返回任务中心</Link></>
  if (!task) return null

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">任务详情 · <span className="mono">{task.id}</span></div>
          <div className="page-desc">异步工单执行状态 · 由 Server worker 抢占并经 Agent 执行</div>
        </div>
        <Link to="/tasks" className="btn">← 任务中心</Link>
      </div>

      <div className="grid g4" style={{ marginBottom: 16 }}>
        <div className="card stat">
          <div className="stat-label">状态</div>
          <div style={{ marginTop: 8 }}><StatusBadge status={task.status} /></div>
        </div>
        <div className="card stat">
          <div className="stat-label">尝试次数</div>
          <div className="stat-val" style={{ fontSize: 22 }}>{task.attempt_count}</div>
        </div>
        <div className="card stat">
          <div className="stat-label">任务类型</div>
          <div className="stat-val mono" style={{ fontSize: 16 }}>{task.type}</div>
        </div>
        <div className="card stat">
          <div className="stat-label">下次重试</div>
          <div className="stat-val" style={{ fontSize: 16 }}>{fmtTime(task.next_retry_at)}</div>
        </div>
      </div>

      <div className="grid g2">
        <div className="card">
          <div className="card-head"><div className="card-title">基本信息</div></div>
          <div className="card-body" style={{ padding: 0 }}>
            <table>
              <tbody>
                <tr><td className="sub">任务 ID</td><td className="mono">{task.id}</td></tr>
                <tr><td className="sub">cluster_id</td><td className="mono">{task.cluster_id || '—'}</td></tr>
                <tr><td className="sub">创建</td><td>{fmtTime(task.created_at)}</td></tr>
                <tr><td className="sub">开始</td><td>{fmtTime(task.started_at)}</td></tr>
                <tr><td className="sub">结束</td><td>{fmtTime(task.finished_at)}</td></tr>
                <tr><td className="sub">执行者</td><td className="mono">{task.lease_owner || '—'}</td></tr>
                {task.error_code && <tr><td className="sub">错误码</td><td className="mono">{task.error_code}</td></tr>}
                {task.error_message && <tr><td className="sub">错误信息</td><td>{task.error_message}</td></tr>}
              </tbody>
            </table>
          </div>
        </div>
        <div className="card">
          <div className="card-head"><div className="card-title">任务参数</div></div>
          <div className="card-body">
            <pre style={{ background: '#0f172a', color: '#94a3b8', padding: 14, borderRadius: 8, fontSize: 11, overflow: 'auto', margin: 0 }}>
              {JSON.stringify(task.params, null, 2)}
            </pre>
            <div className="sub" style={{ marginTop: 14, lineHeight: 1.8 }}>
              状态流转：PENDING → RUNNING → SUCCESS / FAILED / CANCELLED（ADR-25）。
              重试/取消属于写操作，须先切换到目标集群后在对应功能页执行。
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
