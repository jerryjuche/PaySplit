import { useState } from 'react'
import { Link, Navigate, useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { m } from 'motion/react'
import { api } from '../api'
import { useAuth } from '../auth'
import { AuthBlock, AuthFrame } from '../components/AuthFrame'
import { PasswordInput } from '../components/PasswordInput'

function BrandMark() {
  return (
    <div className="auth-logo">
      <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
        <path d="M4 8V6a2 2 0 0 1 2-2h2" />
        <path d="M16 4h2a2 2 0 0 1 2 2v2" />
        <path d="M20 16v2a2 2 0 0 1-2 2h-2" />
        <path d="M8 20H6a2 2 0 0 1-2-2v-2" />
      </svg>
    </div>
  )
}

export function ForgotPasswordPage() {
  const location = useLocation()
  const [params] = useSearchParams()
  const state = (location.state as { admin?: boolean; email?: string } | null) ?? null
  const admin = Boolean(state?.admin) || params.get('admin') === '1'
  const loginPath = admin ? '/admin/login' : '/login'
  const [email, setEmail] = useState(state?.email ?? '')
  const [sentTo, setSentTo] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const sent = sentTo !== ''

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    const address = email.trim().toLowerCase()
    if (!address) {
      setError('Enter the email address for your account.')
      return
    }
    setBusy(true)
    try {
      if (admin) await api.adminForgotPassword(address)
      else await api.forgotPassword(address)
      setSentTo(address)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not request a reset link.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame backTo={loginPath}>
      <AuthBlock className="p-heading">
        <BrandMark />
        {admin ? <span className="p-mode-pill">Admin reset</span> : null}
        <h1 className="p-title">Forgot password?</h1>
        <p className="p-sub">
          Enter the email address linked to your account. We will send you a secure reset link.
        </p>
      </AuthBlock>

      {sent ? (
        <>
          <AuthBlock>
            <div className="p-scan-wrap">
              <span className="p-scan" aria-hidden="true">
                <svg width="26" height="26" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <rect x="3" y="5" width="18" height="14" rx="2" />
                  <path d="m3 7 9 6 9-6" />
                </svg>
              </span>
            </div>
            <div className="p-notice" role="status">
              We sent a password reset link to <strong>{sentTo}</strong>. Check your inbox and spam folder.
              The link opens the PaySplit reset page and expires in 1 hour.
            </div>
          </AuthBlock>
          <AuthBlock className="p-submit">
            <m.button
              type="button"
              className="p-btn p-btn-ghost"
              whileTap={{ scale: 0.98 }}
              onClick={() => {
                setSentTo('')
                setError('')
              }}
            >
              Use a different email
            </m.button>
          </AuthBlock>
        </>
      ) : (
        <>
          {error ? (
            <AuthBlock>
              <div className="p-error" role="alert">
                {error}
              </div>
            </AuthBlock>
          ) : null}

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
                {busy ? 'Sending…' : 'Send reset link'}
              </m.button>
            </AuthBlock>
          </form>
        </>
      )}

      <AuthBlock className="p-bottom">
        <p className="p-bottom-text">
          <Link to={loginPath} className="p-link">
            Back to login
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
  const { logout } = useAuth()
  const urlToken = (params.get('token') ?? params.get('reset_token') ?? '').trim()
  const admin = params.get('admin') === '1'
  const loginPath = admin ? '/admin/login' : '/login'
  const [token, setToken] = useState(urlToken)
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const hasToken = Boolean(urlToken)
  const longEnough = password.length >= 8
  const matches = confirm.length > 0 && password === confirm

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    const resetToken = token.trim()
    if (!resetToken) {
      setError('Open the reset link from your email, or paste the reset token below.')
      return
    }
    if (!longEnough) {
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
      await logout()
      navigate(loginPath, {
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
    <AuthFrame backTo={loginPath}>
      <AuthBlock className="p-heading">
        <BrandMark />
        {admin ? <span className="p-mode-pill">Admin reset</span> : null}
        <h1 className="p-title">Reset password</h1>
        <p className="p-sub">
          {hasToken
            ? 'Choose a new password for your account.'
            : 'Enter the reset token from your email, then choose a new password.'}
        </p>
      </AuthBlock>

      {!hasToken ? (
        <>
          <AuthBlock>
            <div className="p-notice">
              Open the reset link in your email to fill this page automatically. You can also paste the
              token from the email below.
            </div>
          </AuthBlock>
          <AuthBlock className="p-field">
            <label className="p-label" htmlFor="reset-token">
              Reset token
            </label>
            <input
              id="reset-token"
              className="p-input"
              value={token}
              onChange={(e) => setToken(e.target.value)}
              placeholder="Paste the token from your email"
              autoComplete="off"
              spellCheck={false}
            />
          </AuthBlock>
        </>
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
            New password
          </label>
          <PasswordInput
            id="reset-password"
            value={password}
            onChange={setPassword}
            autoComplete="new-password"
            placeholder="At least 8 characters"
          />
          <ul className="p-rules">
            <li className={longEnough ? 'p-rule met' : 'p-rule'}>At least 8 characters</li>
            <li className={matches ? 'p-rule met' : 'p-rule'}>Both passwords match</li>
          </ul>
        </AuthBlock>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="reset-confirm">
            Confirm new password
          </label>
          <PasswordInput
            id="reset-confirm"
            value={confirm}
            onChange={setConfirm}
            autoComplete="new-password"
            placeholder="Repeat your new password"
          />
        </AuthBlock>

        <AuthBlock className="p-submit">
          <m.button type="submit" className="p-btn" whileTap={{ scale: 0.98 }} disabled={busy}>
            {busy ? 'Resetting…' : 'Reset password'}
          </m.button>
        </AuthBlock>
      </form>

      <AuthBlock className="p-bottom">
        <p className="p-bottom-text">
          <Link to={loginPath} className="p-link">
            Back to login
          </Link>
        </p>
      </AuthBlock>
    </AuthFrame>
  )
}
