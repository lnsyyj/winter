import { createContext, useCallback, useContext, useState, type ReactNode } from 'react'
import { useI18n } from '../i18n'

type ConfirmOptions = {
  title: string
  message: string
  confirmText?: string
  danger?: boolean
}

type ConfirmFn = (options: ConfirmOptions) => Promise<boolean>

const ConfirmContext = createContext<ConfirmFn | null>(null)

export function ConfirmProvider({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  const [options, setOptions] = useState<ConfirmOptions | null>(null)
  const [resolver, setResolver] = useState<((value: boolean) => void) | null>(null)

  const confirm = useCallback<ConfirmFn>((opts) => {
    setOptions(opts)
    return new Promise<boolean>((resolve) => setResolver(() => resolve))
  }, [])

  const finish = (value: boolean) => {
    resolver?.(value)
    setResolver(null)
    setOptions(null)
  }

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      {options && (
        <>
          <div className="drawer-mask show" onClick={() => finish(false)} />
          <div style={{
            position: 'fixed', top: '50%', left: '50%', transform: 'translate(-50%,-50%)',
            zIndex: 60, width: 420, background: '#fff', borderRadius: 12,
            boxShadow: '0 8px 30px rgba(15,23,42,.2)', padding: 22,
          }}>
            <div style={{ fontWeight: 600, fontSize: 15, marginBottom: 10 }}>{options.title}</div>
            <div style={{ color: 'var(--muted)', fontSize: 13, lineHeight: 1.7 }}>{options.message}</div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 22 }}>
              <button className="btn" onClick={() => finish(false)}>{t('common.cancel')}</button>
              <button
                className={options.danger ? 'btn btn-danger' : 'btn btn-primary'}
                onClick={() => finish(true)}
              >
                {options.confirmText ?? t('common.confirm')}
              </button>
            </div>
          </div>
        </>
      )}
    </ConfirmContext.Provider>
  )
}

export function useConfirm(): ConfirmFn {
  const ctx = useContext(ConfirmContext)
  if (!ctx) throw new Error('useConfirm must be used within ConfirmProvider')
  return ctx
}
