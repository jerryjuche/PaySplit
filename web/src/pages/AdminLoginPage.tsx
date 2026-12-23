import { useState } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { AdminLogoMark } from '../components/AdminIcons'

export function AdminLoginPage() {
  const { user, login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const notice = (location.state as { notice?: string } | null)?.notice
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(true)
  const [showPassword, setShowPassword] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (user?.role === 'admin' && !user.must_change_password) {
    return <Navigate to="/admin" replace />
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setBusy(true)
    try {
      const res = await login(email.trim(), password, true)
      navigate(res.user.role === 'admin' ? '/admin' : '/dashboard', { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not sign in.')
    } finally {
      setBusy(false)
    }
  }

  async function forgotPassword(event: React.MouseEvent) {
    event.preventDefault()
    if (!email.trim()) {
      setError('Enter your admin email first, then select Forgot password.')
      return
    }
    setError('')
    try {
      await api.adminForgotPassword(email.trim())
      navigate('/forgot-password', { replace: true, state: { admin: true, email: email.trim() } })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not start a password reset.')
    }
  }

  return (
    <div className="adm-login-page">
      <div className="adm-login-modal">
        <div className="adm-login-head">
          <AdminLogoMark size={26} />
          <span>Paysplit</span>
        </div>

        <div className="adm-login-body">
          <h1>Welcome back!</h1>
          <p>Please enter your details, to log in to your account</p>

          {notice ? (
            <div className="adm-alert success" role="status">
              {notice}
            </div>
          ) : null}
          {error ? (
            <div className="adm-alert danger" role="alert">
              {error}
            </div>
          ) : null}

          <form onSubmit={submit} className="adm-login-form">
            <label className="adm-field">
              <span>Email</span>
              <input
                type="email"
                autoComplete="username"
                placeholder="Enter your email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
            </label>

            <div className="adm-field">
              <span>Password</span>
              <div className="adm-password-wrap">
                <input
                  type={showPassword ? 'text' : 'password'}
                  autoComplete="current-password"
                  placeholder="••••••••"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
                <button
                  type="button"
                  className="adm-password-toggle"
                  aria-label={showPassword ? 'Hide password' : 'Show password'}
                  onClick={() => setShowPassword((v) => !v)}
                >
                  {showPassword ? (
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
                      <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8Z" />
                      <circle cx="12" cy="12" r="3" />
                    </svg>
                  ) : (
                    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round">
                      <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94" />
                      <path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19" />
                      <path d="M14.12 14.12a3 3 0 1 1-4.24-4.24" />
                      <path d="m1 1 22 22" />
                    </svg>
                  )}
                </button>
              </div>
            </div>

            <div className="adm-login-row">
              <label className="adm-check">
                <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
                <span>Remember for 30 days</span>
              </label>
              <a href="/forgot-password" className="adm-link" onClick={forgotPassword}>
                Forgot password
              </a>
            </div>

            <button type="submit" className="adm-btn primary block" disabled={busy}>
              {busy ? 'Signing in…' : 'Confirm'}
            </button>
          </form>
        </div>

        <div className="adm-login-foot">
          <div className="adm-login-foot-left">
            <span>PaySplit 2026</span>
            <span>Terms of Use</span>
            <span>Privacy Policy</span>
          </div>
          <div className="adm-login-foot-right">
            <span>English</span>
            <span>United States</span>
          </div>
        </div>
      </div>
      <Link to="/login" className="adm-login-back">
        ← Customer sign in
      </Link>
    </div>
  )
}
