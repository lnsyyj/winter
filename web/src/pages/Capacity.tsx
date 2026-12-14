// Capacity page (extension smoke test): read-only view built purely by reusing
// ClusterContext and shared ui components — no new API method, type or store.
//
// Data: derives capability counts from the clusters already loaded by the
// cluster store; respects the current cluster selection. No fetching of its own.
// Side effects: none (renders derived data only).
import { useCluster } from '../stores/cluster'
import { Badge, HealthBadge } from '../components/ui'
import { useI18n } from '../i18n'

// Extension smoke test: a read-only page built only by reusing ClusterContext
// and shared ui components. No new API method, no new type, no new store.
export default function Capacity() {
  const { t } = useI18n()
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
          <div className="page-title">{t('cap.title')}</div>
          <div className="page-desc">
            {t('cap.desc')} · {currentCluster ? t('cap.scopeCurrent', { name: currentCluster.name }) : t('cap.scopeAll')}
          </div>
        </div>
      </div>

      <div className="grid g3" style={{ marginBottom: 16 }}>
        {byCapability.map((x) => (
          <div className="card stat" key={x.cap}>
            <div className="stat-label">{x.cap}</div>
            <div className="stat-val">{x.count}</div>
            <div className="stat-foot">{t('cap.unit')}</div>
          </div>
        ))}
      </div>

      <div className="card">
        <div className="card-head"><div className="card-title">{t('cap.overview')}</div></div>
        {visible.length === 0 ? (
          <div className="empty">{t('cap.empty')}</div>
        ) : (
          <table>
            <thead><tr><th>{t('cap.col.cluster')}</th><th>{t('cap.col.capability')}</th><th>{t('cap.col.health')}</th><th>{t('cap.col.drift')}</th></tr></thead>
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
