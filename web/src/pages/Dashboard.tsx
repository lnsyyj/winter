// Dashboard page: top-line counters (clusters, tasks, queue depth).
//
// Data: one useRequest that fires three API calls in parallel via Promise.all
// (cluster list, task list, queue stats) and folds them into one view model.
// deps=[] means it fetches once on mount; use the shared ErrorBox on failure.
//
// Side effects: three GET requests on mount; renders links to task/queue pages.
import { Link } from 'react-router-dom'
import { clusterApi, systemApi, taskApi } from '../api/resources'
import { ErrorBox } from '../components/ui'
import { useRequest } from '../hooks/useRequest'
import { useI18n } from '../i18n'

export default function Dashboard() {
  const { t } = useI18n()
  const { data, error, traceId } = useRequest(
    async () => {
      const [c, t, q] = await Promise.all([
        clusterApi.list({ size: 1 }),
        taskApi.list({ size: 1 }),
        systemApi.queue(),
      ])
      return { clusters: c.total, tasks: t.total, queue: q }
    },
    [],
  )
  const clusters = data?.clusters ?? null
  const tasks = data?.tasks ?? null
  const queue = data?.queue ?? null

  const cards = [
    { label: t('dash.clusters'), value: clusters ?? '—', foot: t('dash.clustersFoot'), to: '/fleet' }, // 集群总数 → 舰队页
    { label: t('dash.tasks'), value: tasks ?? '—', foot: t('dash.tasksFoot'), to: '/tasks' }, // 任务总数 → 任务页
    { label: t('dash.queue'), value: queue?.depth ?? '—', foot: 'PENDING/RUNNING', to: '/tasks' }, // 队列深度 → 任务页
    { label: t('dash.oldest'), value: queue ? `${queue.oldest_task_age_seconds}s` : '—', foot: t('dash.oldestFoot'), to: '/tasks' }, // 最早待办年龄 → 任务页
  ]

  // Render: page heading, then error box (if any), then the 4 metric cards,
  // then an ownership/legend note. Each card is a Link to its detail page.
  return (
    <div>
      {/* 页头：标题与说明，均走 i18n */}
      <div className="page-head">
        <div>
          <div className="page-title">{t('dash.title')}</div>
          <div className="page-desc">{t('dash.desc')}</div>
        </div>
      </div>

      {/* 失败态：有错误时显示统一错误框（含 trace id 供排查），成功时隐藏 */}
      {error && <ErrorBox message={error} traceId={traceId} />}

      {/* 四个统计卡片：值为 null 时显示 '—'，整卡可点击跳转到对应页面 */}
      <div className="grid g4">
        {cards.map((c) => (
          <Link key={c.label} to={c.to} className="card stat" style={{ cursor: 'pointer' }}>
            <div className="stat-label">{c.label} <span style={{ marginLeft: 'auto' }}>→</span></div>
            <div className="stat-val">{c.value}</div>
            <div className="stat-foot">{c.foot}</div>
          </Link>
        ))}
      </div>

      {/* 归属说明卡：解释各指标对应哪个后端接口，纯静态文案 */}
      <div className="card" style={{ marginTop: 16 }}>
        <div className="card-body" style={{ padding: 18 }}>
          <div style={{ fontWeight: 600, marginBottom: 12 }}>{t('dash.ownership')}</div>
          <div style={{ fontSize: 12, color: 'var(--muted)', lineHeight: 2 }}>
            <b>{t('fleet.health')}</b> → {t('nav.fleet')}　·　<b>{t('dash.tasks')}</b> → {t('nav.tasks')}　·　<b>{t('dash.queue')}</b> → GET /v1/system/queue.
            {t('dash.note')}
          </div>
        </div>
      </div>
    </div>
  )
}
