import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import ErrorBoundary from './components/ErrorBoundary'
import { ToastProvider } from './components/Toast'
import { ConfirmProvider } from './components/Confirm'
import { AuthProvider, useAuth } from './stores/auth'
import { ClusterProvider } from './stores/cluster'
import { loadTokens } from './api/client'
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

function RequireAuth({ children }: { children: React.ReactNode }) {
  const { user, loading } = useAuth()
  if (loading) return <div className="loading">加载中…</div>
  if (!user) return <Navigate to="/login" replace />
  return <>{children}</>
}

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
      <Route path="/" element={<Navigate to={loadTokens() ? '/fleet' : '/login'} replace />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary>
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
    </ErrorBoundary>
  </StrictMode>,
)
