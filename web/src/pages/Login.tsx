// Login page: username/password form that delegates to the auth store.
//
// Behaviour: on submit, calls signIn (which sets HttpOnly cookies); on success
// navigates to /fleet with replace so the back button cannot return to login.
// While busy the button is disabled; errors show the server message when an
// ApiFailure is thrown, otherwise a localized generic fallback.
//
// Side effects: network request via auth store; navigation. Reads/writes local form state.
import { useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router-dom'
import { useAuth } from '../stores/auth'
import { ApiFailure } from '../api/client'
import { useI18n } from '../i18n'

export default function Login() {
  const { t } = useI18n()
  const { signIn } = useAuth()
  const navigate = useNavigate()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  // submit handles the form event: prevents default, clears prior errors,
  // awaits signIn, then navigates to /fleet. On failure it shows the API message
  // or a localized fallback; finally re-enables the button.
  // Side effects: network request, navigation, local state updates.
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await signIn(username, password)
      navigate('/fleet', { replace: true })
    } catch (err) {
      setError(err instanceof ApiFailure ? err.message : t('validate.signInFailed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="login-wrap">
      <form className="login-card" onSubmit={submit}>
        <h1>{t('login.title')}</h1>
        <p>{t('login.subtitle')}</p>
        {error && <div className="error-box">{error}</div>}
        <div className="field">
          <label htmlFor="username">{t('login.username')}</label>
          <input
            id="username"
            className="input"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            required
          />
        </div>
        <div className="field">
          <label htmlFor="password">{t('login.password')}</label>
          <input
            id="password"
            className="input"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />
        </div>
        <button className="btn btn-primary" type="submit" disabled={busy}>
          {busy ? t('login.submitting') : t('login.submit')}
        </button>
      </form>
    </div>
  )
}
