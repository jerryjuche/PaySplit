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
    <AuthFrame
      backTo="/login"
      topRight={
        <span className="p-top-text">
          Already have an account?{' '}
          <Link to="/login" className="p-link">
            Login
          </Link>
        </span>
      }
    >
      <AuthBlock className="p-heading">
        <h1 className="p-title">Create Account</h1>
        <p className="p-sub">Enter your details, to create your account</p>
      </AuthBlock>

      {error ? (
        <AuthBlock>
          <div className="p-error" role="alert">
            {error}
          </div>
        </AuthBlock>
      ) : null}

      <form onSubmit={submit} className="p-form p-form-tall">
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
            placeholder="e.g John"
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
            placeholder="e.g John"
            required
          />
        </AuthBlock>

        <AuthBlock className="p-field">
          <label className="p-label" htmlFor="register-email">
            Email Address
          </label>
          <input
            id="register-email"
            className="p-input"
            type="email"
            value={form.email}
            onChange={(e) => change('email', e.target.value)}
            autoComplete="email"
            placeholder="e.g John@gmail.com"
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
            {busy ? 'Creating account…' : 'Sign Up'}
          </m.button>
        </AuthBlock>
      </form>
    </AuthFrame>
  )
}
