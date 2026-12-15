import { useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { ApiError } from '../api'
import { useAuth } from '../auth'
import { Alert, Button, ErrorText, Field, Input } from '../ui'

export function LoginPage() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [admin, setAdmin] = useState(false)
  const [error, setError] = useState('')
  const [adminDenied, setAdminDenied] = useState(false)
  const [busy, setBusy] = useState(false)

  const notice = (location.state as { notice?: string } | null)?.notice
  const from = (location.state as { from?: string } | null)?.from

  function switchMode(nextAdmin: boolean) {
    setAdmin(nextAdmin)
    setError('')
    setAdminDenied(false)
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setAdminDenied(false)
    setBusy(true)
    try {
      const res = await login(email.trim(), password, admin)
      navigate(from || (res.user.role === 'admin' ? '/admin' : '/dashboard'), { replace: true })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not sign in.')
      setAdminDenied(admin && err instanceof ApiError && err.status === 403)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="auth-shell">
      <div className="auth-visual">
        <div className="auth-brand">
          <div className="brand-mark large">P</div>
          <strong>PaySplit</strong>
        </div>
        <div className="auth-copy">
          <div className="eyebrow light">Salary, on autopilot</div>
          <h1>Every payday, everything in its place.</h1>
          <p>
            Receive your salary, split it across savings, bills and family transfers, and keep a clean record of
            every movement.
          </p>
        </div>
        <div className="auth-points">
          <span>✓ Salary account</span>
          <span>✓ Fixed or percentage splits</span>
          <span>✓ Sandbox pay-ins</span>
        </div>
        <div className="auth-footnote">Test environment. No real money moves.</div>
      </div>

      <div className="auth-panel">
        <div className="auth-card">
          <div className="auth-tabs">
            <button type="button" className={!admin ? 'active' : ''} onClick={() => switchMode(false)}>
              Customer
            </button>
            <button type="button" className={admin ? 'active' : ''} onClick={() => switchMode(true)}>
              Admin
            </button>
          </div>

          <h2>{admin ? 'Admin sign in' : 'Welcome back'}</h2>
          <p className="muted">
            {admin ? 'Oversee customers, pay-ins and split runs.' : 'Sign in to manage your salary and splits.'}
          </p>

          {notice ? <Alert tone="success">{notice}</Alert> : null}
          {error ? <Alert tone="danger">{error}</Alert> : null}
          {adminDenied ? (
            <p className="auth-switch">
              <button type="button" className="text-link" onClick={() => switchMode(false)}>
                Sign in on the Customer tab instead
              </button>
            </p>
          ) : null}

          <form onSubmit={submit} className="stack">
            <Field label="Email address">
              <Input
                type="email"
                autoComplete="email"
                placeholder="you@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
              />
            </Field>
            <Field label="Password">
              <Input
                type="password"
                autoComplete="current-password"
                placeholder="At least 8 characters"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </Field>
            <ErrorText />
            <Button type="submit" loading={busy} className="btn-block">
              {busy ? 'Signing in…' : admin ? 'Enter admin console' : 'Sign in'}
            </Button>
          </form>

          {!admin ? (
            <p className="auth-switch">
              New to PaySplit? <Link to="/register">Create an account</Link>
            </p>
          ) : (
            <p className="auth-switch muted">Admin accounts are provisioned by the PaySplit team.</p>
          )}
        </div>
      </div>
    </div>
  )
}
