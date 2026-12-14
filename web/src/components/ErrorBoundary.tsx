import { Component, type ErrorInfo, type ReactNode } from 'react'

type State = { error: Error | null }

// ErrorBoundary contains render errors so one bad page cannot blank the whole console.
//
// Props: children — the subtree to guard (the entire app in main.tsx).
// State: error — captured exception; non-null triggers the fallback UI.
//
// Key behaviour: getDerivedStateFromError stores the error; componentDidCatch
// logs it with the React component stack. The fallback shows error.message and
// a reload button. Note: the fallback text is intentionally Chinese (UI copy),
// while code logs stay English (§4.1).
// Side effects: logs to console; renders fallback UI on error.
export default class ErrorBoundary extends Component<{ children: ReactNode }, State> {
  state: State = { error: null }

  // getDerivedStateFromError puts the thrown error into state so render()
  // can show the fallback. Parameter: error — the caught exception.
  // Returns: new State. Side effects: none (React calls this during render).
  static getDerivedStateFromError(error: Error): State {
    return { error }
  }

  // componentDidCatch logs the error and React component stack for diagnosis.
  // Parameters: error (the exception), info (React component stack).
  // Returns: void. Side effect: console.error with a structured message.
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
