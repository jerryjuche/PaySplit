import { useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { Alert, Button, Field, Input } from '../ui'

export function VerifyEmailPage() {
  const location = useLocation()
  const navigate = useNavigate()
  const { user, refreshUser } = useAuth()
  const initialEmail = (location.state as { email?: string } | null)?.email ?? user?.email ?? ''
  const [email, setEmail] = useState(initialEmail)
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)
  const [resending, setResending] = useState(false)

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    setBusy(true)
    try {
      await api.verifyEmail(email.trim().toLowerCase(), code.trim())
      const refreshed = await refreshUser()
      navigate(refreshed ? '/dashboard' : '/login', {
        replace: true,
        state: { notice: 'Email verified. Sign in to continue.' },
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not verify that code.')
    } finally {
      setBusy(false)
    }
  }

  async function resend() {
    setError('')
    setNotice('')
    setResending(true)
    try {
      await api.resendVerification(email.trim().toLowerCase())
      setNotice('A fresh code was requested. Check the inbox for this address.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not resend the code.')
    } finally {
      setResending(false)
    }
  }

  return (
    <div className="centered-page">
      <div className="auth-card verify-card">
        <div className="verify-icon">✉</div>
        <h2>Verify your email</h2>
        <p className="muted">Enter the 6-digit code sent to {email || 'your inbox'}.</p>
        {notice ? <Alert tone="success">{notice}</Alert> : null}
        {error ? <Alert tone="danger">{error}</Alert> : null}
        <form onSubmit={submit} className="stack">
          <Field label="Email address">
            <Input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          </Field>
          <Field label="Verification code">
            <Input
              inputMode="numeric"
              pattern="\d{6}"
              maxLength={6}
              className="code-input"
              placeholder="000000"
              value={code}
              onChange={(e) => setCode(e.target.value.replace(/\D/g, ''))}
              required
            />
          </Field>
          <Button type="submit" loading={busy} className="btn-block">
            Verify email
          </Button>
        </form>
        <div className="verify-actions">
          <Button type="button" variant="ghost" onClick={resend} loading={resending}>
            Resend code
          </Button>
          <Link to="/dashboard">Continue to dashboard</Link>
        </div>
        <p className="muted small">
          In this test environment, email delivery depends on the backend mail provider. Ask the operator to read the
          verification code from the API logs if the message does not arrive.
        </p>
      </div>
    </div>
  )
}
