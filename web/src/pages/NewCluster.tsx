import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { clusterApi } from '../api/resources'
import { ApiFailure } from '../api/client'
import type { ClusterCapability } from '../types/api'

const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i

const STEPS = ['基本信息', '纳管模式', '确认提交']

export default function NewCluster() {
  const navigate = useNavigate()
  const [step, setStep] = useState(0)
  const [name, setName] = useState('')
  const [capability, setCapability] = useState<ClusterCapability>('managed')
  const [fsid, setFsid] = useState('')
  const [azId, setAzId] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const validateStep = (): boolean => {
    setError('')
    if (step === 0) {
      if (!name.trim()) { setError('Cluster name is required'); return false }
      if (name.length > 128) { setError('Cluster name exceeds 128 characters'); return false }
    }
    if (step === 1) {
      if (fsid.trim() && !UUID_RE.test(fsid.trim())) { setError('FSID must be a valid UUID'); return false }
      if (azId.trim() && !UUID_RE.test(azId.trim())) { setError('AZ ID must be a valid UUID'); return false }
    }
    return true
  }

  const next = () => {
    if (!validateStep()) return
    setStep((s) => Math.min(s + 1, STEPS.length - 1))
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!validateStep()) return
    setBusy(true)
    setError('')
    try {
      const result = await clusterApi.create({
        name: name.trim(),
        capability,
        ...(fsid.trim() ? { fsid: fsid.trim() } : {}),
        ...(azId.trim() ? { az_id: azId.trim() } : {}),
      })
      // Writes are async work orders; take the user to the task to watch progress.
      navigate(`/tasks/${result.task_id}`, { replace: true })
    } catch (err) {
      setError(err instanceof ApiFailure ? err.message : 'Submit failed, please retry')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">新建集群</div>
          <div className="page-desc">所有变更都落为异步工单，提交后到任务中心跟踪进度</div>
        </div>
      </div>

      <div className="card" style={{ maxWidth: 720 }}>
        <div className="card-head">
          <div className="card-title">创建向导</div>
          <div style={{ fontSize: 12, color: 'var(--muted)' }}>步骤 {step + 1} / {STEPS.length}</div>
        </div>
        <div className="card-body">
          <div style={{ display: 'flex', gap: 8, marginBottom: 24 }}>
            {STEPS.map((s, i) => (
              <div
                key={s}
                style={{
                  flex: 1, padding: '8px 10px', borderRadius: 7, fontSize: 12,
                  background: i === step ? '#dbeafe' : i < step ? '#dcfce7' : '#f1f5f9',
                  color: i === step ? '#1e40af' : i < step ? '#166534' : '#64748b',
                }}
              >
                {i < step ? '✓ ' : `${i + 1}. `}{s}
              </div>
            ))}
          </div>

          {error && <div className="error-box">{error}</div>}

          <form onSubmit={submit}>
            {step === 0 && (
              <>
                <div className="field">
                  <label htmlFor="cname">集群名称（必填）</label>
                  <input
                    id="cname"
                    className="input"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="如 ceph-prod-02"
                    maxLength={128}
                    autoFocus
                  />
                </div>
                <div className="sub" style={{ marginTop: 10 }}>
                  名称在平台内唯一标识一个集群，最长 128 字符。
                </div>
              </>
            )}

            {step === 1 && (
              <>
                <div className="field">
                  <label htmlFor="cap">纳管模式</label>
                  <select
                    id="cap"
                    className="select"
                    value={capability}
                    onChange={(e) => setCapability(e.target.value as ClusterCapability)}
                  >
                    <option value="managed">managed（平台完全纳管）</option>
                    <option value="limited">limited（受限纳管）</option>
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="fsid">FSID（可选，UUID）</label>
                  <input
                    id="fsid"
                    className="input mono"
                    value={fsid}
                    onChange={(e) => setFsid(e.target.value)}
                    placeholder="留空由 Agent 生成"
                  />
                </div>
                <div className="field">
                  <label htmlFor="azid">可用区 AZ ID（可选，UUID）</label>
                  <input
                    id="azid"
                    className="input mono"
                    value={azId}
                    onChange={(e) => setAzId(e.target.value)}
                    placeholder="留空则不绑定"
                  />
                </div>
                <div className="sub" style={{ marginTop: 10 }}>
                  managed / limited 是后端的纳管模式，不是 RBD/RGW/CephFS 存储类型。
                </div>
              </>
            )}

            {step === 2 && (
              <>
                <table>
                  <tbody>
                    <tr><td className="sub">集群名称</td><td>{name}</td></tr>
                    <tr><td className="sub">纳管模式</td><td><span className="badge b-info">{capability}</span></td></tr>
                    <tr><td className="sub">FSID</td><td className="mono">{fsid || '（自动）'}</td></tr>
                    <tr><td className="sub">AZ ID</td><td className="mono">{azId || '（不绑定）'}</td></tr>
                    <tr><td className="sub">执行方式</td><td>异步工单 cluster.create，由 Agent 经 cephadm 完成 bootstrap</td></tr>
                  </tbody>
                </table>
                <div className="sub" style={{ marginTop: 14 }}>
                  提交后返回 task_id，实际集群创建由 Agent 消费工单完成，本页不直接建集群（ADR-35）。
                </div>
              </>
            )}

            <div style={{ display: 'flex', gap: 10, marginTop: 24 }}>
              {step > 0 && (
                <button type="button" className="btn" onClick={() => { setError(''); setStep((s) => s - 1) }}>
                  上一步
                </button>
              )}
              {step < STEPS.length - 1 ? (
                <button type="button" className="btn btn-primary" onClick={next}>下一步</button>
              ) : (
                <button type="submit" className="btn btn-primary" disabled={busy}>
                  {busy ? '提交中…' : '提交创建工单'}
                </button>
              )}
              <button type="button" className="btn" onClick={() => navigate('/fleet')}>取消</button>
            </div>
          </form>
        </div>
      </div>
    </div>
  )
}
