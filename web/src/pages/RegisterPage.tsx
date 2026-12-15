import { useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth'
import { Alert, Button, Field, Input } from '../ui'

export function RegisterPage() {
  const { register } = useAuth()
  const navigate = useNavigate()
  const [form, setForm] = useState({
    first_name: '',
    last_name: '',
    email: '',
    phone: '',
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
        email: form.email.trim(),
        first_name: form.first_name.trim(),
        last_name: form.last_name.trim(),
        phone: form.phone.trim(),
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
    <div className="auth-shell">
      <div className="auth-visual">
        <div className="auth-brand">
          <div className="brand-mark large">P</div>
          <strong>PaySplit</strong>
        </div>
        <div className="auth-copy">
          <div className="eyebrow light">Built for Nigerian salaries</div>
          <h1>Set the plan once. Let payday do the rest.</h1>
          <p>Create wallets, save beneficiaries, and choose exactly how every naira is divided.</p>
        </div>
        <div className="auth-points">
          <span>✓ Bank-grade transfer flow</span>
          <span>✓ Transparent split history</span>
          <span>✓ Verify with BVN or NIN</span>
        </div>
        <div className="auth-footnote">Test environment. No real money moves.</div>
      </div>

      <div className="auth-panel">
        <div className="auth-card wide">
          <h2>Create your account</h2>
          <p className="muted">Start with your name and a verified email.</p>
          {error ? <Alert tone="danger">{error}</Alert> : null}

          <form onSubmit={submit} className="stack">
            <div className="form-grid two">
              <Field label="First name">
                <Input
                  value={form.first_name}
                  onChange={(e) => change('first_name', e.target.value)}
                  autoComplete="given-name"
                  required
                />
              </Field>
              <Field label="Last name">
                <Input
                  value={form.last_name}
                  onChange={(e) => change('last_name', e.target.value)}
                  autoComplete="family-name"
                  required
                />
              </Field>
            </div>
            <Field label="Email address">
              <Input
                type="email"
                value={form.email}
                onChange={(e) => change('email', e.target.value)}
                autoComplete="email"
                required
              />
            </Field>
            <Field label="Phone number" hint="Optional now, required before KYC.">
              <Input
                value={form.phone}
                onChange={(e) => change('phone', e.target.value)}
                autoComplete="tel"
                placeholder="080..."
              />
            </Field>
            <div className="form-grid two">
              <Field label="Password">
                <Input
                  type="password"
                  value={form.password}
                  onChange={(e) => change('password', e.target.value)}
                  autoComplete="new-password"
                  required
                />
              </Field>
              <Field label="Confirm password">
                <Input
                  type="password"
                  value={form.confirm_password}
                  onChange={(e) => change('confirm_password', e.target.value)}
                  autoComplete="new-password"
                  required
                />
              </Field>
            </div>
            <Button type="submit" loading={busy} className="btn-block">
              {busy ? 'Creating account…' : 'Create account'}
            </Button>
          </form>

          <p className="auth-switch">
            Already have an account? <Link to="/login">Sign in</Link>
          </p>
        </div>
      </div>
    </div>
  )
}
