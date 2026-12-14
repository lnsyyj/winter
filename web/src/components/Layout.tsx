import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from '../stores/auth'
import { useCluster } from '../stores/cluster'
import { useI18n, type Locale } from '../i18n'
import type { TranslationKey } from '../i18n/zh-CN'

// Keep nav destinations in one place; labels are resolved through i18n so a
// locale switch updates titles and the active crumb together.
// NAV: grouped route definitions with TranslationKey labels (compile-checked).
// TITLES: maps pathname -> translation key for the breadcrumb title.
const NAV: { group: TranslationKey; items: { to: string; label: TranslationKey; icon: string }[] }[] = [
  {
    group: 'nav.group.global',
    items: [
      { to: '/fleet', label: 'nav.fleet', icon: '◈' },
      { to: '/clusters/new', label: 'nav.newCluster', icon: '＋' },
      { to: '/dashboard', label: 'nav.dashboard', icon: '▦' },
      { to: '/capacity', label: 'nav.capacity', icon: '▤' },
    ],
  },
  {
    group: 'nav.group.ops',
    items: [
      { to: '/tasks', label: 'nav.tasks', icon: '▶' },
    ],
  },
]

const TITLES: Record<string, TranslationKey> = {
  '/fleet': 'nav.fleet',
  '/clusters/new': 'nav.newCluster',
  '/dashboard': 'nav.dashboard',
  '/capacity': 'nav.capacity',
  '/tasks': 'nav.tasks',
}

// Layout is the authenticated app shell: sidebar navigation + topbar + <Outlet/>.
//
// Side effects: reads auth/cluster/i18n stores; locale and cluster selectors
// write through to those stores (which persist to localStorage); signOut clears
// the session. No data fetching happens here — the cluster store owns that.
export default function Layout() {
  const { user, signOut } = useAuth()
  const { clusters, currentClusterId, setCurrentClusterId } = useCluster()
  const { t, locale, setLocale } = useI18n()
  const loc = useLocation()
  const title = t(TITLES[loc.pathname] ?? 'shell.console')

  return (
    <div className="app">
      {/* 侧边栏：Logo + 分组导航(NavLink 自动高亮当前路由) + 页脚 */}
      <aside className="sidebar">
        <div className="logo">
          <div className="logo-mark">W</div>
          <div>
            <div>Winter</div>
            <div style={{ fontSize: 10, color: '#64748b' }}>{t('shell.tagline')}</div>
          </div>
        </div>
        {/* 导航项来自 NAV 常量，标签走 i18n；NavLink 的 isActive 决定高亮样式 */}
        <nav className="nav">
          {NAV.map((g) => (
            <div className="nav-group" key={g.group}>
              <div className="nav-title">{t(g.group)}</div>
              {g.items.map((it) => (
                <NavLink
                  key={it.to}
                  to={it.to}
                  className={({ isActive }) => `nav-item${isActive ? ' active' : ''}`}
                >
                  <span className="ico">{it.icon}</span>
                  {t(it.label)}
                </NavLink>
              ))}
            </div>
          ))}
        </nav>
        <div className="sidebar-foot">
          {t('shell.footer')}
        </div>
      </aside>

      {/* 主区：顶栏 + <Outlet/>(由路由决定渲染哪个页面) */}
      <div className="main">
        {/* 顶栏：面包屑(当前页标题) + 语言切换 + 集群选择 + 用户/登出 */}
        <header className="topbar">
          <div className="crumb">{t('shell.console')} / <b>{title}</b></div>
          <div className="top-right">
            {/* 语言切换：写入 i18n store，触发全站文案重渲染 */}
            <select
              className="select"
              style={{ width: 78, padding: '5px 6px' }}
              value={locale}
              onChange={(e) => setLocale(e.target.value as Locale)}
              aria-label={t('shell.language')}
            >
              <option value="zh-CN">中文</option>
              <option value="en-US">English</option>
            </select>
            <span style={{ fontSize: 12, color: 'var(--muted)' }}>{t('shell.currentCluster')}</span>
            {/* 集群选择：写入 cluster store（含 localStorage 持久化）；空值=全部集群 */}
            <select
              className="select"
              style={{ width: 180, padding: '5px 9px' }}
              value={currentClusterId}
              onChange={(e) => setCurrentClusterId(e.target.value)}
              aria-label={t('shell.currentCluster')}
            >
              <option value="">{t('shell.allClusters')}</option>
              {clusters.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
            </select>
            <span className="badge b-ok" style={{ fontSize: 11 }}>{t('shell.realBackend')}</span>
            <div className="user-chip">
              <div className="avatar">{user?.username?.slice(0, 1).toUpperCase() ?? '?'}</div>
              <span>{user?.username ?? '—'}</span>
            </div>
            <span className="sub">{user?.role ?? '—'}</span>
            <button className="btn btn-sm" onClick={() => { void signOut() }}>{t('shell.signOut')}</button>
          </div>
        </header>
        {/* 路由内容出口：具体页面由此挂载 */}
        <main className="content">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
