import { useState } from 'react'
import { Link, Navigate, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { m } from 'motion/react'
import { api } from '../api'
import { AuthBlock, AuthFrame } from '../components/AuthFrame'
import { PasswordInput } from '../components/PasswordInput'

export function ForgotPasswordPage() {
  const location = useLocation()
  const [params] = useSearchParams()
  const admin = Boolean((location.state as { admin?: boolean } | null)?.admin) || params.get('admin') === '1'
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setBusy(true)
    try {
      if (admin) await api.adminForgotPassword(email.trim().toLowerCase())
      else await api.forgotPassword(email.trim().toLowerCase())
      setSent(true)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not request a reset link.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame backTo="/login">
      <AuthBlock className="p-heading">
        <h1 className="p-title">Forgot Password</h1>
        <p className="p-sub">Enter your registered email to reset password</p>
      </AuthBlock>

      {sent ? (
        <AuthBlock>
          <div className="p-notice">
            Check your inbox. If an account exists for <strong>{email.trim().toLowerCase()}</strong>, we sent a reset link.
            Open the link in the email. If it does not work, open{' '}
            <Link to="/reset-password" className="p-link">Reset Password</Link> and paste the token from the email.
          </div>
        </AuthBlock>
      ) : null}
      {error ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            {error}
          </div>
        </AuthBlock>
      ) : null}

      {!sent ? (
        <form onSubmit={submit} className="p-form">
          <AuthBlock className="p-field">
            <label className="p-label" htmlFor="forgot-email">
              Email
            </label>
            <input
              id="forgot-email"
              className="p-input"
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              autoComplete="email"
              placeholder="Enter your email"
              required
            />
          </AuthBlock>
          <AuthBlock className="p-submit">
            <m.button type="submit" className="p-btn" whileTap={{ scale: 0.98 }} disabled={busy}>
              {busy ? 'Sending…' : 'Continue'}
            </m.button>
          </AuthBlock>
        </form>
      ) : null}

      <AuthBlock className="p-bottom">
        <p className="p-bottom-text">
          <Link to="/login" className="p-link">
            Back to Login
          </Link>
        </p>
      </AuthBlock>
    </AuthFrame>
  )
}

export function ResetLinkRedirect() {
  const [params] = useSearchParams()
  const token = params.get('reset_token') ?? params.get('token') ?? ''
  const admin = params.get('admin') ?? ''
  const next = new URLSearchParams()
  if (token) next.set('token', token)
  if (admin) next.set('admin', admin)
  return <Navigate to={`/reset-password${next.toString() ? `?${next}` : ''}`} replace />
}

export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const urlToken = (params.get('token') ?? params.get('reset_token') ?? '').trim()
  const admin = params.get('admin') === '1'
  const [token, setToken] = useState(urlToken)
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    const resetToken = token.trim()
    if (!resetToken) {
      setError('Paste the reset token from your email, or open the link in the email.')
      return
    }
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
      if (admin) await api.adminResetPassword(resetToken, password)
      else await api.resetPassword(resetToken, password)
      navigate(admin ? '/admin/login' : '/login', {
        replace: true,
        state: { notice: 'Password reset. Sign in with your new password.' },
      })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not reset the password.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame backTo="/login">
      <AuthBlock className="p-heading">
        {admin ? <span className="p-mode-pill">Admin reset</span> : null}
        <h1 className="p-title">Reset Password</h1>
        <p className="p-sub">Kindly enter your new password</p>
      </AuthBlock>

      {!urlToken ? (
        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="reset-token">Reset token</label>
          <input
            id="reset-token"
            className="p-input"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder="Paste the token from your email"
            autoComplete="off"
          />
        </AuthBlock>
      ) : null}
      {error ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            {error}
          </div>
        </AuthBlock>
      ) : null}

      <form onSubmit={submit} className="p-form">
        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="reset-password">
            Password
          </label>
          <PasswordInput
            id="reset-password"
            value={password}
            onChange={setPassword}
            autoComplete="new-password"
          />
        </AuthBlock>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="reset-confirm">
            Confirm Password
          </label>
          <PasswordInput
            id="reset-confirm"
            value={confirm}
            onChange={setConfirm}
            autoComplete="new-password"
          />
        </AuthBlock>

        <AuthBlock className="p-submit">
          <m.button type="submit" className="p-btn" whileTap={{ scale: 0.98 }} disabled={busy}>
            {busy ? 'Saving…' : 'Continue'}
          </m.button>
        </AuthBlock>
      </form>
    </AuthFrame>
  )
}
