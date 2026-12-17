import { useRef, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import { ApiError } from '../api'
import { useAuth } from '../auth'
import { AuthBlock, AuthFrame } from '../components/AuthFrame'
import { PasswordInput } from '../components/PasswordInput'

export function LoginPage() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const emailRef = useRef<HTMLInputElement>(null)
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

  function switchAccount() {
    setEmail('')
    setPassword('')
    setError('')
    setAdminDenied(false)
    setAdmin(false)
    emailRef.current?.focus()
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
      if (!admin && err instanceof ApiError && err.code === 'EMAIL_NOT_VERIFIED') {
        navigate('/verify', { replace: true, state: { email: email.trim().toLowerCase() } })
        return
      }
      setError(err instanceof Error ? err.message : 'Could not sign in.')
      setAdminDenied(admin && err instanceof ApiError && err.status === 403)
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame topRight={<>Don&apos;t have an account? <Link to="/register" className="p-link">Sign Up</Link></>}>
      <AuthBlock className="p-heading">
        <div className="auth-logo">
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M4 8V6a2 2 0 0 1 2-2h2" />
            <path d="M16 4h2a2 2 0 0 1 2 2v2" />
            <path d="M20 16v2a2 2 0 0 1-2 2h-2" />
            <path d="M8 20H6a2 2 0 0 1-2-2v-2" />
          </svg>
        </div>
        {admin ? <span className="p-mode-pill">Admin sign in</span> : null}
        <h1 className="p-title">Welcome back!</h1>
        <p className="p-sub">Enter your details, to log in to your account</p>
      </AuthBlock>

      {notice ? (
        <AuthBlock>
          <div className="p-notice">{notice}</div>
        </AuthBlock>
      ) : null}
      {error ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            {error}
            {adminDenied ? (
              <>
                {' '}
                <button type="button" className="p-link p-link-button" onClick={() => switchMode(false)}>
                  Use the customer sign in.
                </button>
              </>
            ) : null}
          </div>
        </AuthBlock>
      ) : null}

      <form onSubmit={submit} className="p-form">
        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="login-email">
            Email
          </label>
          <input
            id="login-email"
            ref={emailRef}
            className="p-input"
            type="email"
            autoComplete="email"
            placeholder="Enter your email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
          />
        </AuthBlock>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="login-password">
            Password
          </label>
          <PasswordInput
            id="login-password"
            value={password}
            onChange={setPassword}
            autoComplete="current-password"
          />
        </AuthBlock>

        <AuthBlock className="p-options-row">
          <label className="p-checkbox">
            <input type="checkbox" />
            <span>Remember for 30 days</span>
          </label>
          <Link to="/forgot-password" state={{ admin }} className="p-link p-link-small">
            Forgot password
          </Link>
        </AuthBlock>

        <AuthBlock>
          <m.button type="submit" className="p-btn" whileTap={{ scale: 0.98 }} disabled={busy}>
            {busy ? 'Logging in…' : 'Login'}
          </m.button>
        </AuthBlock>
      </form>

      <AuthBlock className="p-bottom">
        <p className="p-bottom-text">
          Not Progress?{' '}
          <button type="button" className="p-link p-link-button" onClick={switchAccount}>
            Switch Account
          </button>
        </p>
      </AuthBlock>
    </AuthFrame>
  )
}
