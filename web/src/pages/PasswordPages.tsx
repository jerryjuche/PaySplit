import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { Alert, Button, Field, Input } from '../ui'

export function ForgotPasswordPage() {
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setBusy(true)
    try {
      await api.forgotPassword(email.trim().toLowerCase())
      setSent(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not request a reset link.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="centered-page">
      <div className="auth-card">
        <h2>Reset your password</h2>
        <p className="muted">We will email a one-time reset link if the account exists.</p>
        {sent ? (
          <Alert tone="success">
            Request accepted. Check the inbox for this address. In the test environment, the operator may need to read
            the reset link from the API logs.
          </Alert>
        ) : null}
        {error ? <Alert tone="danger">{error}</Alert> : null}
        {!sent ? (
          <form onSubmit={submit} className="stack">
            <Field label="Email address">
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                autoComplete="email"
                required
              />
            </Field>
            <Button type="submit" loading={busy} className="btn-block">
              Send reset link
            </Button>
          </form>
        ) : null}
        <p className="auth-switch">
          <Link to="/login">Back to sign in</Link>
        </p>
      </div>
    </div>
  )
}

export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const [token, setToken] = useState(params.get('token') ?? '')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    if (password.length < 8) {
      setError('Use at least 8 characters for the new password.')
      return
    }
    if (password !== confirm) {
      setError('The passwords do not match.')
      return
    }
    setBusy(true)
    try {
      await api.resetPassword(token.trim(), password)
      navigate('/login', { replace: true, state: { notice: 'Password reset. Sign in with your new password.' } })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not reset the password.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="centered-page">
      <div className="auth-card">
        <h2>Choose a new password</h2>
        <p className="muted">Reset links expire and can only be used once.</p>
        {error ? <Alert tone="danger">{error}</Alert> : null}
        <form onSubmit={submit} className="stack">
          <Field label="Reset token" hint="Paste the token from the email or use the link.">
            <Input value={token} onChange={(e) => setToken(e.target.value)} required />
          </Field>
          <Field label="New password">
            <Input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="new-password"
              required
            />
          </Field>
          <Field label="Confirm new password">
            <Input
              type="password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              autoComplete="new-password"
              required
            />
          </Field>
          <Button type="submit" loading={busy} className="btn-block">
            Reset password
          </Button>
        </form>
        <p className="auth-switch">
          <Link to="/login">Back to sign in</Link>
        </p>
      </div>
    </div>
  )
}
