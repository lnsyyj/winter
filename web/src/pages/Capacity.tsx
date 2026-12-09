import { useCluster } from '../stores/cluster'
import { Badge, HealthBadge } from '../components/ui'

// Extension smoke test: a read-only page built only by reusing ClusterContext
// and shared ui components. No new API method, no new type, no new store.
export default function Capacity() {
  const { clusters, currentCluster, currentClusterId } = useCluster()
  const visible = currentClusterId ? clusters.filter((c) => c.id === currentClusterId) : clusters

  const byCapability = ['RBD', 'RGW', 'CephFS'].map((cap) => ({
    cap,
    count: visible.filter((c) => c.capability === cap).length,
  }))

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">容量摘要</div>
          <div className="page-desc">
            按当前集群上下文汇总 Ceph 能力分布 · {currentCluster ? `当前：${currentCluster.name}` : '全部集群'}
          </div>
        </div>
      </div>

      <div className="grid g3" style={{ marginBottom: 16 }}>
        {byCapability.map((x) => (
          <div className="card stat" key={x.cap}>
            <div className="stat-label">{x.cap}</div>
            <div className="stat-val">{x.count}</div>
            <div className="stat-foot">个集群</div>
          </div>
        ))}
      </div>

      <div className="card">
        <div className="card-head"><div className="card-title">集群健康概览</div></div>
        {visible.length === 0 ? (
          <div className="empty">当前范围没有集群</div>
        ) : (
          <table>
            <thead><tr><th>集群</th><th>能力</th><th>健康</th><th>状态漂移</th></tr></thead>
            <tbody>
              {visible.map((c) => (
                <tr key={c.id}>
                  <td>{c.name}</td>
                  <td><Badge kind="info">{c.capability}</Badge></td>
                  <td><HealthBadge health={c.health} /></td>
                  <td>{c.drift_state}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </div>
  )
}
