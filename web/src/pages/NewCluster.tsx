// New-cluster page: multi-step wizard that submits a cluster.create task.
//
// Steps: basic info -> mode/capability -> confirmation. Local form state only;
// nothing is created until the final step submits an async task via the API
// (server returns 202 + task_id; the actual bootstrap is done by an Agent).
//
// Validation: name length, UUID format for fsid/az_id, matching ADR/server rules.
// Side effects: POST /clusters on submit; navigation/notification on success.
import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { clusterApi } from '../api/resources'
import { ApiFailure } from '../api/client'
import type { ClusterCapability } from '../types/api'
import { useI18n } from '../i18n'
import type { TranslationKey } from '../i18n/zh-CN'

// UUID_RE validates optional fsid/az_id inputs (UUID v1-5) before submission,
// matching the server-side validation to avoid a wasted round trip.
const UUID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i

// STEPS are the wizard step labels; keys are compile-checked against the dictionary.
const STEPS: TranslationKey[] = ['new.step.basic', 'new.step.mode', 'new.step.confirm']

export default function NewCluster() {
  const { t } = useI18n()
  const navigate = useNavigate()
  const [step, setStep] = useState(0)
  const [name, setName] = useState('')
  const [capability, setCapability] = useState<ClusterCapability>('managed')
  const [fsid, setFsid] = useState('')
  const [azId, setAzId] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  // validateStep validates the CURRENT step before advancing/submitting.
  // Step 0: name required and <=128 chars; Step 1: optional fsid/az_id must be
  // valid UUIDs. Returns false and sets a localized error on failure.
  // Side effect: updates error state. Pure otherwise.
  const validateStep = (): boolean => {
    setError('')
    if (step === 0) {
      if (!name.trim()) { setError(t('validate.nameRequired')); return false }
      if (name.length > 128) { setError(t('validate.nameTooLong')); return false }
    }
    if (step === 1) {
      if (fsid.trim() && !UUID_RE.test(fsid.trim())) { setError(t('validate.fsidInvalid')); return false }
      if (azId.trim() && !UUID_RE.test(azId.trim())) { setError(t('validate.azidInvalid')); return false }
    }
    return true
  }

  // next: validates the current step then advances, clamped to the last step.
  // Side effect: updates step state (no navigation, no network).
  const next = () => {
    if (!validateStep()) return
    setStep((s) => Math.min(s + 1, STEPS.length - 1))
  }

  // submit: validates, then POSTs cluster.create as an async work order.
  // On success navigates to the resulting task (replace, so back cannot resubmit);
  // the actual cluster bootstrap is performed later by an Agent.
  // Side effects: network POST + navigation; busy flag disables double-submit.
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
      setError(err instanceof ApiFailure ? err.message : t('validate.submitFailed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div>
      <div className="page-head">
        <div>
          <div className="page-title">{t('new.title')}</div>
          <div className="page-desc">{t('new.desc')}</div>
        </div>
      </div>

      <div className="card" style={{ maxWidth: 720 }}>
        <div className="card-head">
          <div className="card-title">{t('new.wizard')}</div>
          <div style={{ fontSize: 12, color: 'var(--muted)' }}>{t('new.step', { current: step + 1, total: STEPS.length })}</div>
        </div>
        <div className="card-body">
          <div style={{ display: 'flex', gap: 8, marginBottom: 24 }}>
            {/* 步骤条：当前步蓝色、已完成绿色、未到灰色——纯视觉状态，无交互 */}
            {STEPS.map((stepKey, i) => (
              <div
                key={stepKey}
                style={{
                  flex: 1, padding: '8px 10px', borderRadius: 7, fontSize: 12,
                  background: i === step ? '#dbeafe' : i < step ? '#dcfce7' : '#f1f5f9',
                  color: i === step ? '#1e40af' : i < step ? '#166534' : '#64748b',
                }}
              >
                {i < step ? '✓ ' : `${i + 1}. `}{t(stepKey)}
              </div>
            ))}
          </div>

          {error && <div className="error-box">{error}</div>}

          <form onSubmit={submit}>
            {/* 步骤 1：集群名称（必填、maxLength=128 与服务端校验一致） */}
            {step === 0 && (
              <>
                <div className="field">
                  <label htmlFor="cname">{t('new.name')}</label>
                  <input
                    id="cname"
                    className="input"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder={t('new.namePlaceholder')}
                    maxLength={128}
                    autoFocus
                  />
                </div>
                <div className="sub" style={{ marginTop: 10 }}>
                  {t('new.nameHint')}
                </div>
              </>
            )}

            {/* 步骤 2：capability 下拉 + 可选 fsid/az_id（提交前由 UUID_RE 校验） */}
            {step === 1 && (
              <>
                <div className="field">
                  <label htmlFor="cap">{t('new.capability')}</label>
                  <select
                    id="cap"
                    className="select"
                    value={capability}
                    onChange={(e) => setCapability(e.target.value as ClusterCapability)}
                  >
                    <option value="managed">{t('new.cap.managed')}</option>
                    <option value="limited">{t('new.cap.limited')}</option>
                  </select>
                </div>
                <div className="field">
                  <label htmlFor="fsid">{t('new.fsid')}</label>
                  <input
                    id="fsid"
                    className="input mono"
                    value={fsid}
                    onChange={(e) => setFsid(e.target.value)}
                    placeholder={t('new.fsidPlaceholder')}
                  />
                </div>
                <div className="field">
                  <label htmlFor="azid">{t('new.azid')}</label>
                  <input
                    id="azid"
                    className="input mono"
                    value={azId}
                    onChange={(e) => setAzId(e.target.value)}
                    placeholder={t('new.azidPlaceholder')}
                  />
                </div>
                <div className="sub" style={{ marginTop: 10 }}>
                  {t('new.capNote')}
                </div>
              </>
            )}

            {/* 步骤 3：确认表——展示即将提交的参数；空 fsid/az_id 显示"自动生成/未绑定" */}
            {step === 2 && (
              <>
                <table>
                  <tbody>
                    <tr><td className="sub">{t('new.confirm.name')}</td><td>{name}</td></tr>
                    <tr><td className="sub">{t('new.confirm.capability')}</td><td><span className="badge b-info">{capability}</span></td></tr>
                    <tr><td className="sub">FSID</td><td className="mono">{fsid || t('new.auto')}</td></tr>
                    <tr><td className="sub">AZ ID</td><td className="mono">{azId || t('new.unbound')}</td></tr>
                    <tr><td className="sub">{t('new.confirm.execution')}</td><td>{t('new.confirm.executionValue')}</td></tr>
                  </tbody>
                </table>
                <div className="sub" style={{ marginTop: 14 }}>
                  {t('new.note')}
                </div>
              </>
            )}

            <div style={{ display: 'flex', gap: 10, marginTop: 24 }}>
              {/* 导航按钮：上一步(仅 step>0) / 下一步(校验后) / 提交(末步, busy 时禁用) / 取消(返回舰队页) */}
              {step > 0 && (
                <button type="button" className="btn" onClick={() => { setError(''); setStep((s) => s - 1) }}>
                  {t('new.prev')}
                </button>
              )}
              {step < STEPS.length - 1 ? (
                <button type="button" className="btn btn-primary" onClick={next}>{t('new.next')}</button>
              ) : (
                <button type="submit" className="btn btn-primary" disabled={busy}>
                  {busy ? t('new.submitting') : t('new.submit')}
                </button>
              )}
              <button type="button" className="btn" onClick={() => navigate('/fleet')}>{t('common.cancel')}</button>
            </div>
          </form>
        </div>
      </div>
    </div>
  )
}
