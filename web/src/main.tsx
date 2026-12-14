import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import ErrorBoundary from './components/ErrorBoundary'
import { ToastProvider } from './components/Toast'
import { ConfirmProvider } from './components/Confirm'
import { AuthProvider, useAuth } from './stores/auth'
import { ClusterProvider } from './stores/cluster'
import Layout from './components/Layout'
import Login from './pages/Login'
import Fleet from './pages/Fleet'
import Dashboard from './pages/Dashboard'
import Tasks from './pages/Tasks'
import TaskDetailPage from './pages/TaskDetailPage'
import NewCluster from './pages/NewCluster'
import Capacity from './pages/Capacity'
import RequireRole from './components/RequireRole'
import './styles.css'
import { I18nProvider, useI18n } from './i18n'

// RequireAuth gates private routes on the current session.
//
// Props:
//   - children: the protected route element(s).
//
// Behaviour: while the auth store is loading it renders a localized loading
// indicator; with no authenticated user it redirects to /login (replace, so
// the back button cannot return to the protected page); otherwise it renders
// children unchanged.
//
// Side effects: navigation via <Navigate>. Reads auth + i18n contexts.
function RequireAuth({ children }: { children: React.ReactNode }) {
  const { user, loading } = useAuth()
  const { t } = useI18n()
  if (loading) return <div className="loading">{t('common.loading')}</div>
  if (!user) return <Navigate to="/login" replace />
  return <>{children}</>
}

// App owns the top-level route table.
//
// Routes:
//   - /login is public; an already-authenticated user is bounced to /fleet.
//   - /fleet, /dashboard, /tasks, /tasks/:id, /capacity require auth and are
//     wrapped in Layout; /clusters/new additionally requires the operator role.
//   - / redirects to /fleet; unknown paths redirect to /.
//
// Side effects: navigation via <Navigate>; reads auth context to decide redirects.
function App() {
  const { user } = useAuth()
  return (
    <Routes>
      <Route path="/login" element={user ? <Navigate to="/fleet" replace /> : <Login />} />
      <Route
        element={<RequireAuth><Layout /></RequireAuth>}
      >
        <Route path="/fleet" element={<Fleet />} />
        <Route path="/dashboard" element={<Dashboard />} />
        <Route path="/tasks" element={<Tasks />} />
        <Route path="/tasks/:id" element={<TaskDetailPage />} />
        <Route path="/clusters/new" element={<RequireRole><NewCluster /></RequireRole>} />
        <Route path="/capacity" element={<Capacity />} />
      </Route>
      <Route path="/" element={<Navigate to="/fleet" replace />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

// Mount the React tree into #root.
//
// Provider order is deliberate and must not be reordered: ErrorBoundary is
// outermost so render errors anywhere are contained; I18nProvider must wrap
// every component that calls useI18n (including Toast/Confirm/Auth providers,
// which localize their own messages); BrowserRouter provides routing inside it.
// Side effect: takes over the #root DOM node permanently.
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary>
      <I18nProvider>
        <BrowserRouter>
          <ToastProvider>
            <ConfirmProvider>
              <AuthProvider>
                <ClusterProvider>
                  <App />
                </ClusterProvider>
              </AuthProvider>
            </ConfirmProvider>
          </ToastProvider>
        </BrowserRouter>
      </I18nProvider>
    </ErrorBoundary>
  </StrictMode>,
)
