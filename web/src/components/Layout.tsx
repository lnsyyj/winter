import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from '../stores/auth'
import { useCluster } from '../stores/cluster'

const NAV = [
  {
    group: '全局',
    items: [
      { to: '/fleet', label: '集群状态总览', icon: '◈' },
      { to: '/clusters/new', label: '新建集群', icon: '＋' },
      { to: '/dashboard', label: '运营看板', icon: '▦' },
      { to: '/capacity', label: '容量摘要', icon: '▤' },
    ],
  },
  {
    group: '运维',
    items: [
      { to: '/tasks', label: '任务中心', icon: '▶' },
    ],
  },
]

const TITLES: Record<string, string> = {
  '/fleet': '集群状态总览',
  '/clusters/new': '新建集群',
  '/dashboard': '运营看板',
  '/capacity': '容量摘要',
  '/tasks': '任务中心',
}

export default function Layout() {
  const { user, signOut } = useAuth()
  const { clusters, currentClusterId, setCurrentClusterId } = useCluster()
  const loc = useLocation()
  const title = TITLES[loc.pathname] ?? '控制台'

  return (
    <div className="app">
      <aside className="sidebar">
        <div className="logo">
          <div className="logo-mark">W</div>
          <div>
            <div>Winter</div>
            <div style={{ fontSize: 10, color: '#64748b' }}>Ceph 存储控制面</div>
          </div>
        </div>
        <nav className="nav">
          {NAV.map((g) => (
            <div className="nav-group" key={g.group}>
              <div className="nav-title">{g.group}</div>
              {g.items.map((it) => (
                <NavLink
                  key={it.to}
                  to={it.to}
                  className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`}
                >
                  <span className="ico">{it.icon}</span>
                  {it.label}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-foot">
          v0.1 · 正式实现 · PostgreSQL
        </div>
      </aside>

      <div className="main">
        <header className="topbar">
          <div className="crumb">控制台 / <b>{title}</b></div>
          <div className="top-right">
            <span style={{ fontSize: 12, color: 'var(--muted)' }}>当前集群</span>
            <select
              className="select"
              style={{ width: 180, padding: '5px 9px' }}
              value={currentClusterId}
              onChange={(e) => setCurrentClusterId(e.target.value)}
              aria-label="当前集群"
            >
              <option value="">全部集群</option>
              {clusters.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
            <span className="badge b-ok" style={{ fontSize: 11 }}>真实后端</span>
            <div className="user-chip">
              <div className="avatar">{user?.username?.slice(0, 1).toUpperCase() ?? '?'}</div>
              <span>{user?.username ?? '—'}</span>
            </div>
            <span className="sub">{user?.role ?? '—'}</span>
          <button className="btn btn-sm" onClick={() => { void signOut() }}>退出</button>
          </div>
        </header>
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
