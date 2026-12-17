import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { m } from 'motion/react'
import { useAuth } from '../auth'
import { AuthBlock, AuthFrame } from '../components/AuthFrame'
import { PasswordInput } from '../components/PasswordInput'

export function RegisterPage() {
  const { register } = useAuth()
  const navigate = useNavigate()
  const [form, setForm] = useState({
    first_name: '',
    last_name: '',
    email: '',
    password: '',
    confirm_password: '',
  })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  function change(key: keyof typeof form, value: string) {
    setForm((prev) => ({ ...prev, [key]: value }))
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    if (form.password.length < 8) {
      setError('Use at least 8 characters for your password.')
      return
    }
    if (form.password !== form.confirm_password) {
      setError('The passwords do not match.')
      return
    }
    setBusy(true)
    try {
      await register({
        email: form.email.trim().toLowerCase(),
        first_name: form.first_name.trim(),
        last_name: form.last_name.trim(),
        password: form.password,
        confirm_password: form.confirm_password,
      })
      navigate('/verify', { replace: true, state: { email: form.email.trim().toLowerCase() } })
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create your account.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthFrame backTo="/login">
      <AuthBlock className="p-heading">
        <div className="auth-logo">
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M4 8V6a2 2 0 0 1 2-2h2" />
            <path d="M16 4h2a2 2 0 0 1 2 2v2" />
            <path d="M20 16v2a2 2 0 0 1-2 2h-2" />
            <path d="M8 20H6a2 2 0 0 1-2-2v-2" />
          </svg>
        </div>
        <h1 className="p-title">Create an account</h1>
        <p className="p-sub">Enter your email to create account</p>
      </AuthBlock>

      {error ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            {error}
          </div>
        </AuthBlock>
      ) : null}

      <form onSubmit={submit} className="p-form p-form-tall">
        <div className="p-form-row">
          <AuthBlock className="p-field">
            <label className="p-label" htmlFor="register-first">
              First Name
            </label>
            <input
              id="register-first"
              className="p-input"
              value={form.first_name}
              onChange={(e) => change('first_name', e.target.value)}
              autoComplete="given-name"
              placeholder="Enter first name"
              required
            />
          </AuthBlock>

          <AuthBlock className="p-field">
            <label className="p-label" htmlFor="register-last">
              Last Name
            </label>
            <input
              id="register-last"
              className="p-input"
              value={form.last_name}
              onChange={(e) => change('last_name', e.target.value)}
              autoComplete="family-name"
              placeholder="Enter last name"
              required
            />
          </AuthBlock>
        </div>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="register-email">
            Email or phone number
          </label>
          <input
            id="register-email"
            className="p-input"
            type="email"
            value={form.email}
            onChange={(e) => change('email', e.target.value)}
            autoComplete="email"
            placeholder="Enter your email/phone number"
            required
          />
        </AuthBlock>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="register-password">
            Password
          </label>
          <PasswordInput
            id="register-password"
            value={form.password}
            onChange={(v) => change('password', v)}
            autoComplete="new-password"
            placeholder="At least 8 characters"
          />
        </AuthBlock>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="register-confirm">
            Confirm Password
          </label>
          <PasswordInput
            id="register-confirm"
            value={form.confirm_password}
            onChange={(v) => change('confirm_password', v)}
            autoComplete="new-password"
            placeholder="Repeat your password"
          />
        </AuthBlock>

        <AuthBlock className="p-submit">
          <m.button type="submit" className="p-btn" whileTap={{ scale: 0.98 }} disabled={busy}>
            {busy ? 'Creating account…' : 'Confirm'}
          </m.button>
        </AuthBlock>
      </form>
      <AuthBlock className="p-bottom">
        <p className="p-bottom-text">
          Already have an account?{' '}
          <Link to="/login" className="p-link">
            Sign in
          </Link>
        </p>
      </AuthBlock>
    </AuthFrame>
  )
}
