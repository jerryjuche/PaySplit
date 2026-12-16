import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { m } from 'motion/react'
import { api } from '../api'
import { AuthBlock, AuthFrame } from '../components/AuthFrame'
import { PasswordInput } from '../components/PasswordInput'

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
    <AuthFrame backTo="/login">
      <AuthBlock className="p-heading">
        <h1 className="p-title">Forgot Password</h1>
        <p className="p-sub">Enter your registered email to reset password</p>
      </AuthBlock>

      {sent ? (
        <AuthBlock>
          <div className="p-notice">
            Check your inbox. If an account exists for <strong>{email.trim().toLowerCase()}</strong>, we sent a link to
            reset your password.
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

export function ResetPasswordPage() {
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const token = (params.get('token') ?? '').trim()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    if (!token) {
      setError('This reset link is invalid or expired. Open the link from your email again.')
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
      await api.resetPassword(token, password)
      navigate('/login', { replace: true, state: { notice: 'Password reset. Sign in with your new password.' } })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not reset the password.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame backTo="/login">
      <AuthBlock className="p-heading">
        <h1 className="p-title">Reset Password</h1>
        <p className="p-sub">Kindly Enter your new Passwod</p>
      </AuthBlock>

      {!token ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            This reset link is invalid or expired. Open the link from your email again.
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
