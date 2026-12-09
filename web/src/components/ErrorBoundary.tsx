import { Component, type ErrorInfo, type ReactNode } from 'react'

type State = { error: Error | null }

// Catches render errors so one bad page cannot blank the whole console.
export default class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null }

  static getDerivedStateFromError(error: Error): State {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('[ErrorBoundary]', error, info.componentStack)
  }

  render() {
    if (!this.state.error) return this.props.children
    return (
      <div style={{ padding: 40, maxWidth: 720, margin: '0 auto' }}>
        <div className="card">
          <div className="card-body">
            <h2 style={{ fontSize: 18, marginBottom: 12 }}>页面渲染出错</h2>
            <p style={{ color: 'var(--muted)', fontSize: 13, marginBottom: 16 }}>
              该页面发生未捕获错误，其他页面不受影响。可刷新重试。
            </p>
            <pre style={{ background: '#0f172a', color: '#94a3b8', padding: 14, borderRadius: 8, fontSize: 11, overflow: 'auto' }}>
              {this.state.error.message}
            </pre>
            <button
              className="btn btn-primary"
              style={{ marginTop: 16 }}
              onClick={() => window.location.reload()}
            >
              刷新页面
            </button>
          </div>
        </div>
      </div>
    )
  }
}
