import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, type NotificationPrefs } from '../api'
import { useAuth } from '../auth'
import type { User } from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  Input,
  Loading,
  PageHeader,
  StatusBadge,
  formatDate,
} from '../ui'

export function SettingsPage() {
  const { user, setUser, logout } = useAuth()
  const [current, setCurrent] = useState<User | null>(user)
  const [form, setForm] = useState({
    first_name: user?.first_name ?? '',
    last_name: user?.last_name ?? '',
    phone: user?.phone ?? '',
    country: user?.country ?? 'NG',
    expected_salary_day: String(user?.expected_salary_day ?? ''),
  })
  const [prefs, setPrefs] = useState<NotificationPrefs>({
    email_salary: true,
    email_splits: true,
    email_transfers: true,
    email_receipts: true,
    notify_push: true,
    notify_sms: true,
  })
  const [loading, setLoading] = useState(true)
  const [savingProfile, setSavingProfile] = useState(false)
  const [savingPrefs, setSavingPrefs] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [deletingAccount, setDeletingAccount] = useState(false)

  useEffect(() => {
    let active = true
    Promise.all([api.me(), api.notifications()])
      .then(([meRes, prefRes]) => {
        if (!active) return
        setCurrent(meRes.user)
        setUser(meRes.user)
        setForm({
          first_name: meRes.user.first_name ?? '',
          last_name: meRes.user.last_name ?? '',
          phone: meRes.user.phone ?? '',
          country: meRes.user.country ?? 'NG',
          expected_salary_day: meRes.user.expected_salary_day
            ? String(meRes.user.expected_salary_day)
            : '',
        })
        setPrefs(prefRes.notifications)
      })
      .catch((err) => active && setError(err instanceof Error ? err.message : 'Could not load settings.'))
      .finally(() => active && setLoading(false))
    return () => {
      active = false
    }
  }, [setUser])

  async function saveProfile(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    setSavingProfile(true)
    try {
      const res = await api.updateMe({
        first_name: form.first_name.trim(),
        last_name: form.last_name.trim(),
        phone: form.phone.trim(),
        country: form.country.trim(),
        expected_salary_day: form.expected_salary_day ? Number(form.expected_salary_day) : undefined,
      })
      setCurrent(res.user)
      setUser(res.user)
      setNotice('Profile updated.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not update your profile.')
    } finally {
      setSavingProfile(false)
    }
  }

  async function togglePref(key: keyof NotificationPrefs) {
    const next = { ...prefs, [key]: !prefs[key] }
    setPrefs(next)
    setError('')
    setNotice('')
    setSavingPrefs(true)
    try {
      const res = await api.updateNotifications(next)
      setPrefs(res.notifications)
      setNotice('Notification preference saved.')
    } catch (err) {
      setPrefs(prefs)
      setError(err instanceof Error ? err.message : 'Could not save notification preferences.')
    } finally {
      setSavingPrefs(false)
    }
  }

  async function handleDeleteAccount() {
    if (!window.confirm('Are you sure you want to permanently delete your PaySplit account? This action cannot be undone.')) return
    setDeletingAccount(true)
    setError('')
    setNotice('')
    try {
      await api.deleteAccount()
      logout()
      setNotice('Your account has been deleted.')
      setDeletingAccount(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete your account.')
      setDeletingAccount(false)
    }
  }

  if (loading) return <Loading label="Loading settings…" />

  return (
    <>
      <PageHeader
        eyebrow="Account"
        title="Settings"
        description="Your profile, notifications and account security."
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}

      <div className="grid two">
        <Card title="Profile">
          <form onSubmit={saveProfile} className="stack">
            <div className="form-grid two">
              <Field label="First name">
                <Input
                  value={form.first_name}
                  onChange={(e) => setForm((f) => ({ ...f, first_name: e.target.value }))}
                  required
                />
              </Field>
              <Field label="Last name">
                <Input
                  value={form.last_name}
                  onChange={(e) => setForm((f) => ({ ...f, last_name: e.target.value }))}
                  required
                />
              </Field>
            </div>
            <Field label="Email address" hint="Contact support to change your email.">
              <Input value={current?.email ?? ''} readOnly />
            </Field>
            <div className="form-grid two">
              <Field label="Phone number">
                <Input
                  value={form.phone}
                  onChange={(e) => setForm((f) => ({ ...f, phone: e.target.value }))}
                />
              </Field>
              <Field label="Country">
                <Input
                  value={form.country}
                  onChange={(e) => setForm((f) => ({ ...f, country: e.target.value.toUpperCase() }))}
                  maxLength={2}
                />
              </Field>
            </div>
            <Field label="Expected salary day" hint="Used for dashboard reminders.">
              <Input
                type="number"
                min={1}
                max={31}
                value={form.expected_salary_day}
                onChange={(e) => setForm((f) => ({ ...f, expected_salary_day: e.target.value }))}
              />
            </Field>
            <Button type="submit" loading={savingProfile}>
              Save profile
            </Button>
          </form>
        </Card>

        <div className="stack gap">
          <Card title="Notifications">
            <p className="muted small">Choose which emails PaySplit sends you.</p>
            <div className="toggle-list">
              <Toggle
                label="Salary received"
                description="When a salary lands in your account"
                checked={prefs.email_salary}
                onChange={() => togglePref('email_salary')}
                disabled={savingPrefs || !current?.email_verified}
              />
              <Toggle
                label="Split completed"
                description="When a split run succeeds or partially completes"
                checked={prefs.email_splits}
                onChange={() => togglePref('email_splits')}
                disabled={savingPrefs || !current?.email_verified}
              />
              <Toggle
                label="Transfers"
                description="When a beneficiary transfer changes status"
                checked={prefs.email_transfers}
                onChange={() => togglePref('email_transfers')}
                disabled={savingPrefs || !current?.email_verified}
              />
              <Toggle
                label="Receipts"
                description="Copies of successful payment receipts"
                checked={prefs.email_receipts}
                onChange={() => togglePref('email_receipts')}
                disabled={savingPrefs || !current?.email_verified}
              />
            </div>
            {!current?.email_verified ? <Alert tone="warning">Verify your email to manage notifications.</Alert> : null}
          </Card>

          <Card title="Account">
            <div className="detail-list">
              <div>
                <span className="muted">Email</span>
                <StatusBadge status={current?.email_verified ? 'verified' : 'pending'} />
              </div>
              <div>
                <span className="muted">KYC</span>
                <StatusBadge status={current?.kyc_status ?? 'not_started'} />
              </div>
              <div>
                <span className="muted">Member since</span>
                <span>{formatDate(current?.created_at)}</span>
              </div>
              <div>
                <span className="muted">Role</span>
                <Badge>{current?.role ?? 'customer'}</Badge>
              </div>
            </div>
            <div className="row gap">
              {!current?.email_verified ? <Link className="btn btn-secondary" to="/verify">Verify email</Link> : null}
              <Button
                variant="danger"
                onClick={() => handleDeleteAccount()}
                disabled={deletingAccount}
              >
                {deletingAccount ? 'Deleting…' : 'Delete account'}
              </Button>
              <Button variant="ghost" onClick={() => logout()}>
                Sign out
              </Button>
            </div>
          </Card>
        </div>
      </div>
    </>
  )
}

function Toggle({
  label,
  description,
  checked,
  onChange,
  disabled,
}: {
  label: string
  description: string
  checked: boolean
  onChange: () => void
  disabled?: boolean
}) {
  return (
    <label className={`toggle-row ${disabled ? 'disabled' : ''}`}>
      <span>
        <strong>{label}</strong>
        <small>{description}</small>
      </span>
      <input type="checkbox" checked={checked} onChange={onChange} disabled={disabled} />
    </label>
  )
}
