import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { clusterApi, systemApi, taskApi } from '../api/resources'
import type { QueueStats } from '../types/api'
import { ErrorBox } from '../components/ui'

export default function Dashboard() {
  const [clusters, setClusters] = useState<number | null>(null)
  const [tasks, setTasks] = useState<number | null>(null)
  const [queue, setQueue] = useState<QueueStats | null>(null)
  const [error, setError] = useState('')

  useEffect(() => {
    Promise.all([
      clusterApi.list({ size: 1 }),
      taskApi.list({ size: 1 }),
      systemApi.queue(),
    ])
      .then(([c, t, q]) => {
        setClusters(c.total)
        setTasks(t.total)
        setQueue(q)
      })
      .catch((e) => setError(e instanceof Error ? e.message : '未知错误'))
  }, [])

  const cards = [
    { label: '集群数', value: clusters ?? '—', foot: '查看集群状态 →', to: '/fleet' },
    { label: '任务总数', value: tasks ?? '—', foot: '去任务中心 →', to: '/tasks' },
    { label: '队列深度', value: queue?.depth ?? '—', foot: 'PENDING/RUNNING', to: '/tasks' },
    { label: '最老任务', value: queue ? `${queue.oldest_task_age_seconds}s` : '—', foot: '队列健康度', to: '/tasks' },
  ]

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">运营看板</div>
          <div className="page-desc">当前范围的数字摘要与跳转入口 · 数据来自后端 API</div>
        </div>
      </div>

      {error && <ErrorBox message={error} />}

      <div className="grid g4">
        {cards.map((c) => (
          <Link key={c.label} to={c.to} className="card stat" style={{ cursor: 'pointer' }}>
            <div className="stat-label">{c.label} <span style={{ marginLeft: 'auto' }}>→</span></div>
            <div className="stat-val">{c.value}</div>
            <div className="stat-foot">{c.foot}</div>
          </Link>
        ))}
      </div>

      <div className="card" style={{ marginTop: 16 }}>
        <div className="card-body" style={{ padding: 18 }}>
          <div style={{ fontWeight: 600, marginBottom: 12 }}>数据归属</div>
          <div style={{ fontSize: 12, color: 'var(--muted)', lineHeight: 2 }}>
            <b>集群健康</b> → 集群状态总览　·　<b>任务执行</b> → 任务中心　·　<b>队列状态</b> → 系统接口 /v1/system/queue。
            本页只做摘要导航，不展示明细列表。
          </div>
        </div>
      </div>
    </div>
  )
}
