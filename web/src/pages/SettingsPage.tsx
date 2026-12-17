import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, type NotificationPrefs } from '../api'
import { useAuth } from '../auth'
import { MobileShell } from '../components/MobileShell'
import type { User } from '../types'
import { Badge, StatusBadge, formatDate } from '../ui'

export function SettingsPage() {
  const { user, setUser, logout } = useAuth()
  const navigate = useNavigate()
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
      await logout()
      navigate('/login')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete your account.')
      setDeletingAccount(false)
    }
  }

  if (loading) {
    return (
      <MobileShell title="Settings" backTo="/profile">
        <div className="pf-empty">Loading settings…</div>
      </MobileShell>
    )
  }

  return (
    <MobileShell title="Settings" backTo="/profile">
      {notice ? <div className="pf-banner">{notice}</div> : null}
      {error ? <div className="pf-banner error">{error}</div> : null}

      <h2 className="pf-section-title">Profile</h2>
      <section className="pf-card pf-form pf-card-pad">
        <form onSubmit={saveProfile} className="pf-form">
          <div className="mn-field-row">
            <label className="pf-field">
              <span>First Name</span>
              <input
                value={form.first_name}
                onChange={(e) => setForm((f) => ({ ...f, first_name: e.target.value }))}
                required
              />
            </label>
            <label className="pf-field">
              <span>Last Name</span>
              <input
                value={form.last_name}
                onChange={(e) => setForm((f) => ({ ...f, last_name: e.target.value }))}
                required
              />
            </label>
          </div>
          <label className="pf-field">
            <span>Email Address</span>
            <input value={current?.email ?? ''} readOnly />
          </label>
          <div className="mn-field-row">
            <label className="pf-field">
              <span>Phone Number</span>
              <input
                value={form.phone}
                onChange={(e) => setForm((f) => ({ ...f, phone: e.target.value }))}
                inputMode="tel"
                placeholder="+2348034567890"
              />
            </label>
            <label className="pf-field">
              <span>Country</span>
              <input
                value={form.country}
                onChange={(e) => setForm((f) => ({ ...f, country: e.target.value.toUpperCase() }))}
                maxLength={2}
                placeholder="NG"
              />
            </label>
          </div>
          <label className="pf-field">
            <span>Expected Salary Day</span>
            <select
              value={form.expected_salary_day}
              onChange={(e) => setForm((f) => ({ ...f, expected_salary_day: e.target.value }))}
            >
              <option value="">Select day</option>
              {Array.from({ length: 31 }, (_, i) => i + 1).map((day) => (
                <option key={day} value={day}>
                  Day {day}
                </option>
              ))}
            </select>
          </label>
          <p className="m-soft-note">Contact support to change your email. Expected salary day drives dashboard reminders.</p>
          <button type="submit" className="p-btn pf-submit" disabled={savingProfile}>
            {savingProfile ? 'Saving…' : 'Save Profile'}
          </button>
        </form>
      </section>

      <h2 className="pf-section-title">Notifications</h2>
      <div className="pf-toggle-cards">
        <div className="pf-card pf-toggle-card mn-toggle-text">
          <span>
            <strong>Salary received</strong>
            <small>When a salary lands in your account</small>
          </span>
          <Toggle
            label="Salary received"
            checked={prefs.email_salary}
            onChange={() => togglePref('email_salary')}
            disabled={savingPrefs || !current?.email_verified}
          />
        </div>
        <div className="pf-card pf-toggle-card mn-toggle-text">
          <span>
            <strong>Split completed</strong>
            <small>When a split run succeeds or partially completes</small>
          </span>
          <Toggle
            label="Split completed"
            checked={prefs.email_splits}
            onChange={() => togglePref('email_splits')}
            disabled={savingPrefs || !current?.email_verified}
          />
        </div>
        <div className="pf-card pf-toggle-card mn-toggle-text">
          <span>
            <strong>Transfers</strong>
            <small>When a beneficiary transfer changes status</small>
          </span>
          <Toggle
            label="Transfers"
            checked={prefs.email_transfers}
            onChange={() => togglePref('email_transfers')}
            disabled={savingPrefs || !current?.email_verified}
          />
        </div>
        <div className="pf-card pf-toggle-card mn-toggle-text">
          <span>
            <strong>Receipts</strong>
            <small>Copies of successful payment receipts</small>
          </span>
          <Toggle
            label="Receipts"
            checked={prefs.email_receipts}
            onChange={() => togglePref('email_receipts')}
            disabled={savingPrefs || !current?.email_verified}
          />
        </div>
      </div>
      {!current?.email_verified ? (
        <div className="pf-banner error">
          Verify your email to manage notifications. <Link to="/verify">Verify email</Link>
        </div>
      ) : null}

      <h2 className="pf-section-title">Account</h2>
      <section className="pf-card pf-card-pad mn-account-rows">
        <div className="mn-account-row">
          <span>Email</span>
          <StatusBadge status={current?.email_verified ? 'verified' : 'pending'} />
        </div>
        <div className="mn-account-row">
          <span>KYC</span>
          <StatusBadge status={current?.kyc_status ?? 'not_started'} />
        </div>
        <div className="mn-account-row">
          <span>Member since</span>
          <strong>{formatDate(current?.created_at)}</strong>
        </div>
        <div className="mn-account-row">
          <span>Role</span>
          <Badge>{current?.role ?? 'customer'}</Badge>
        </div>
      </section>

      <div className="mn-settings-actions">
        {!current?.email_verified ? (
          <Link to="/verify" className="p-btn p-btn-ghost">
            Verify Email
          </Link>
        ) : null}
        <button
          type="button"
          className="m-btn-ghost"
          onClick={() => {
            void logout().then(() => navigate('/login'))
          }}
        >
          Sign Out
        </button>
        <button
          type="button"
          className="m-btn-danger"
          onClick={() => void handleDeleteAccount()}
          disabled={deletingAccount}
        >
          {deletingAccount ? 'Deleting…' : 'Delete Account'}
        </button>
      </div>
    </MobileShell>
  )
}

function Toggle({
  label,
  checked,
  onChange,
  disabled,
}: {
  label: string
  checked: boolean
  onChange: () => void
  disabled?: boolean
}) {
  return (
    <label className={`pf-switch ${disabled ? 'disabled' : ''}`}>
      <input type="checkbox" checked={checked} onChange={onChange} disabled={disabled} aria-label={label} />
      <span />
    </label>
  )
}
