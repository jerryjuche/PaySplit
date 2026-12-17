import { useEffect, useMemo, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api, type NotificationPrefs } from '../api'
import { useAuth } from '../auth'
import { PasswordInput } from '../components/PasswordInput'
import {
  BackIcon,
  BankIcon,
  BellIcon,
  BiometricsIcon,
  CameraIcon,
  ChevronRightIcon,
  CopyIcon,
  LockIcon,
  LogoutIcon,
  PhoneIcon,
  SettingsIcon,
  ShieldIcon,
  TrashIcon,
} from '../components/ProfileIcons'
import type { User, VirtualAccount } from '../types'

const AVATAR_KEY = 'paysplit.avatar'

function accountId(user: User | null) {
  if (!user) return 'USER00000000'
  return `USER${user.id.replace(/-/g, '').slice(-8).toUpperCase()}`
}

function initials(user: User | null) {
  if (!user) return '?'
  return (user.first_name?.[0] ?? user.full_name?.[0] ?? user.email?.[0] ?? '?').toUpperCase()
}

function Avatar({ user, size = 64 }: { user: User | null; size?: number }) {
  const [photo, setPhoto] = useState(() => localStorage.getItem(AVATAR_KEY) ?? '')
  const inputRef = useRef<HTMLInputElement>(null)

  return (
    <div className="pf-avatar-wrap" style={{ width: size, height: size }}>
      {photo ? (
        <img src={photo} alt="" className="pf-avatar-img" />
      ) : (
        <div className="pf-avatar">{initials(user)}</div>
      )}
      <input
        ref={inputRef}
        type="file"
        accept="image/*"
        hidden
        onChange={(event) => {
          const file = event.target.files?.[0]
          if (!file) return
          const reader = new FileReader()
          reader.onload = () => {
            const value = String(reader.result ?? '')
            localStorage.setItem(AVATAR_KEY, value)
            setPhoto(value)
          }
          reader.readAsDataURL(file)
        }}
      />
      <button
        type="button"
        className="pf-camera-btn"
        aria-label="Change photo"
        onClick={() => inputRef.current?.click()}
      >
        <CameraIcon />
      </button>
    </div>
  )
}

function ProfileShell({
  title,
  backTo = '/profile',
  centered = false,
  children,
}: {
  title: string
  backTo?: string
  centered?: boolean
  children: React.ReactNode
}) {
  const navigate = useNavigate()
  return (
    <div className="phone-stage profile-stage">
      <div className="phone-frame profile-frame">
        <div className={`pf-top ${centered ? 'centered' : ''}`}>
          <button type="button" className="circle-back" aria-label="Go back" onClick={() => navigate(backTo)}>
            <BackIcon />
          </button>
          <h1 className="pf-top-title">{title}</h1>
          <span className="circle-back-spacer" />
        </div>
        <div className="phone-body pf-body">{children}</div>
      </div>
    </div>
  )
}

function CopyButton({ value, label = 'Copy' }: { value: string; label?: string }) {
  const [copied, setCopied] = useState(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    } catch {
      setCopied(false)
    }
  }
  return (
    <button type="button" className="pf-copy-btn" aria-label={label} onClick={copy}>
      <CopyIcon size={18} />
      {copied ? <span className="sr-only">Copied</span> : null}
    </button>
  )
}

function MenuRow({
  icon,
  label,
  to,
  onClick,
  danger,
  right,
}: {
  icon?: React.ReactNode
  label: string
  to?: string
  onClick?: () => void
  danger?: boolean
  right?: React.ReactNode
}) {
  const content = (
    <>
      {icon ? <span className={`pf-menu-icon ${danger ? 'danger' : ''}`}>{icon}</span> : null}
      <span className="pf-menu-label">{label}</span>
      <span className="pf-menu-right">{right ?? (to || onClick ? <ChevronRightIcon /> : null)}</span>
    </>
  )
  if (to) {
    return (
      <Link to={to} className={`pf-menu-row ${danger ? 'danger' : ''}`}>
        {content}
      </Link>
    )
  }
  return (
    <button type="button" className={`pf-menu-row ${danger ? 'danger' : ''}`} onClick={onClick}>
      {content}
    </button>
  )
}

function Toggle({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean
  onChange: () => void
  disabled?: boolean
  label: string
}) {
  return (
    <label className={`pf-switch ${disabled ? 'disabled' : ''}`}>
      <input type="checkbox" checked={checked} onChange={onChange} disabled={disabled} aria-label={label} />
      <span />
    </label>
  )
}

export function ProfilePage() {
  const { user, setUser, logout } = useAuth()
  const navigate = useNavigate()
  const [current, setCurrent] = useState<User | null>(user)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [deleting, setDeleting] = useState(false)
  const [savingBiometrics, setSavingBiometrics] = useState(false)

  useEffect(() => {
    let active = true
    api
      .me()
      .then((res) => {
        if (!active) return
        setCurrent(res.user)
        setUser(res.user)
      })
      .catch(() => undefined)
    return () => {
      active = false
    }
  }, [setUser])

  const handle = useMemo(() => {
    const source = current?.first_name || current?.full_name?.split(' ')[0] || current?.email?.split('@')[0] || 'user'
    return '@' + source.toLowerCase().replace(/[^a-z0-9]/g, '')
  }, [current])

  async function toggleBiometrics() {
    if (!current || savingBiometrics) return
    setError('')
    setNotice('')
    setSavingBiometrics(true)
    try {
      const res = await api.updateMe({ biometrics_enabled: !current.biometrics_enabled })
      setCurrent(res.user)
      setUser(res.user)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save biometrics preference.')
    } finally {
      setSavingBiometrics(false)
    }
  }

  async function handleLogout() {
    await logout()
    navigate('/login')
  }

  async function handleDelete() {
    if (!window.confirm('Delete your PaySplit account? This cannot be undone.')) return
    setDeleting(true)
    setError('')
    try {
      await api.deleteAccount()
      await logout()
      navigate('/login')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete your account.')
      setDeleting(false)
    }
  }

  const email = current?.email ?? ''
  const account = accountId(current)

  return (
    <ProfileShell title="Profile" centered backTo="/dashboard">
      {notice ? <div className="pf-banner">{notice}</div> : null}
      {error ? <div className="pf-banner error">{error}</div> : null}

      <section className="pf-card pf-identity">
        <div className="pf-identity-top">
          <Avatar user={current} size={64} />
          <div className="pf-identity-text">
            <strong>{current?.full_name || 'Your profile'}</strong>
            <span>{handle}</span>
          </div>
          <Link to="/profile/details" className="pf-chevron-link" aria-label="Edit profile">
            <ChevronRightIcon size={20} />
          </Link>
        </div>
        <div className="pf-account-id">
          <span>Account ID:</span>
          <strong>{account}</strong>
          <CopyButton value={account} label="Copy account ID" />
        </div>
        <div className="pf-identity-email">{email}</div>
      </section>

      <h2 className="pf-section-title">Main</h2>
      <section className="pf-card pf-menu-card">
        <MenuRow icon={<BankIcon />} label="Account Details" to="/profile/account-details" />
        <MenuRow icon={<BellIcon />} label="Notification Preference" to="/profile/notifications" />
        <MenuRow icon={<SettingsIcon />} label="Settings" to="/settings" />
      </section>

      <h2 className="pf-section-title">Security</h2>
      <section className="pf-card pf-menu-card">
        <MenuRow icon={<LockIcon />} label="Change Password" to="/profile/password" />
        <MenuRow
          icon={<ShieldIcon />}
          label="2 Factor Authentication"
          onClick={() => setNotice('Two factor authentication is not available yet.')}
        />
        <MenuRow icon={<PhoneIcon />} label="Device Management" to="/profile/devices" />
        <MenuRow
          icon={<BiometricsIcon />}
          label="Biometrics"
          right={
            <Toggle
              label="Biometrics"
              checked={Boolean(current?.biometrics_enabled)}
              onChange={toggleBiometrics}
              disabled={savingBiometrics}
            />
          }
        />
      </section>

      <h2 className="pf-section-title">Actions</h2>
      <section className="pf-card pf-menu-card">
        <MenuRow icon={<LogoutIcon />} label="Logout" danger onClick={handleLogout} />
        <MenuRow
          icon={<TrashIcon />}
          label={deleting ? 'Deleting…' : 'Delete Account'}
          danger
          onClick={deleting ? undefined : handleDelete}
        />
      </section>
    </ProfileShell>
  )
}

export function ProfileDetailsPage() {
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const [current, setCurrent] = useState<User | null>(user)
  const [fullName, setFullName] = useState(user?.full_name ?? '')
  const [phoneDigits, setPhoneDigits] = useState(() => {
    const digits = (user?.phone ?? '').replace(/\D/g, '')
    return digits.startsWith('234') ? digits.slice(3) : digits.slice(-10)
  })
  const [expectedDay, setExpectedDay] = useState(user?.expected_salary_day ? String(user.expected_salary_day) : '')
  const [employer, setEmployer] = useState(user?.employer ?? '')
  const [monthlySalary, setMonthlySalary] = useState(
    user?.monthly_salary_kobo ? String(user.monthly_salary_kobo / 100) : '',
  )
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  useEffect(() => {
    let active = true
    api
      .me()
      .then((res) => {
        if (!active) return
        setCurrent(res.user)
        setUser(res.user)
        setFullName(res.user.full_name ?? '')
        const digits = (res.user.phone ?? '').replace(/\D/g, '')
        setPhoneDigits(digits.startsWith('234') ? digits.slice(3) : digits.slice(-10))
        setExpectedDay(res.user.expected_salary_day ? String(res.user.expected_salary_day) : '')
        setEmployer(res.user.employer ?? '')
        setMonthlySalary(res.user.monthly_salary_kobo ? String(res.user.monthly_salary_kobo / 100) : '')
      })
      .catch(() => undefined)
    return () => {
      active = false
    }
  }, [setUser])

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    const parts = fullName.trim().split(/\s+/).filter(Boolean)
    if (parts.length < 2) {
      setError('Enter both your first name and last name.')
      return
    }
    if (phoneDigits.length !== 10) {
      setError('Enter a 10 digit phone number.')
      return
    }
    setSaving(true)
    try {
      const monthlySalaryKobo = Math.round(
        Number(monthlySalary.replace(/[^\d.]/g, '') || '0') * 100,
      )
      const res = await api.updateMe({
        first_name: parts[0],
        last_name: parts.slice(1).join(' '),
        phone: `+234${phoneDigits}`,
        country: 'NG',
        expected_salary_day: expectedDay ? Number(expectedDay) : 0,
        employer: employer.trim(),
        monthly_salary_kobo: monthlySalaryKobo,
      })
      setCurrent(res.user)
      setUser(res.user)
      setNotice('Profile saved.')
      window.setTimeout(() => navigate('/profile'), 700)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save your profile.')
    } finally {
      setSaving(false)
    }
  }

  return (
    <ProfileShell title="Profile Details" backTo="/profile">
      {notice ? <div className="pf-banner">{notice}</div> : null}
      {error ? <div className="pf-banner error">{error}</div> : null}
      {current && !current.email_verified ? (
        <div className="pf-banner error">
          Verify your email before changing your profile. <Link to="/verify">Verify email</Link>
        </div>
      ) : null}

      <form className="pf-form" onSubmit={submit}>
        <div className="pf-details-avatar">
          <Avatar user={current} size={116} />
        </div>

        <label className="pf-field">
          <span>Full Name</span>
          <input value={fullName} onChange={(e) => setFullName(e.target.value)} required />
        </label>

        <label className="pf-field">
          <span>Email</span>
          <input value={current?.email ?? ''} readOnly />
        </label>

        <label className="pf-field">
          <span>Mobile Phone Number</span>
          <div className="pf-phone-input">
            <span className="pf-phone-prefix">+234</span>
            <input
              value={phoneDigits}
              onChange={(e) => setPhoneDigits(e.target.value.replace(/\D/g, '').slice(0, 10))}
              inputMode="numeric"
              placeholder="803 456 7890"
            />
          </div>
        </label>

        <label className="pf-field">
          <span>Employer</span>
          <input value={employer} onChange={(e) => setEmployer(e.target.value)} placeholder="Employer name" />
        </label>

        <label className="pf-field">
          <span>Monthly Salary Amount</span>
          <input
            value={monthlySalary}
            onChange={(e) => setMonthlySalary(e.target.value.replace(/[^\d,.]/g, ''))}
            inputMode="decimal"
            placeholder="e.g. 850,000"
          />
        </label>

        <label className="pf-field">
          <span>Expected Payday</span>
          <select value={expectedDay} onChange={(e) => setExpectedDay(e.target.value)}>
            <option value="">Select</option>
            {Array.from({ length: 31 }, (_, i) => i + 1).map((day) => (
              <option key={day} value={day}>
                {day}
              </option>
            ))}
          </select>
        </label>

        <button type="submit" className="p-btn pf-submit" disabled={saving || !current?.email_verified}>
          {saving ? 'Saving…' : 'Save Changes'}
        </button>
      </form>
    </ProfileShell>
  )
}

export function AccountDetailsPage() {
  const [account, setAccount] = useState<VirtualAccount | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  useEffect(() => {
    let active = true
    api
      .virtualAccount()
      .then((res) => {
        if (active) setAccount(res.virtual_account)
      })
      .catch((err) => {
        if (active && !(err instanceof Error && /not found|no virtual/i.test(err.message))) {
          setError(err instanceof Error ? err.message : 'Could not load your account details.')
        }
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  return (
    <ProfileShell title="Account Details" backTo="/profile">
      {error ? <div className="pf-banner error">{error}</div> : null}
      {loading ? (
        <div className="pf-empty">Loading account details…</div>
      ) : account ? (
        <section className="pf-card pf-bank-card">
          <div className="pf-bank-top">
            <div className="pf-bank-label">
              <span>Account Number</span>
              <CopyButton value={account.account_number} label="Copy account number" />
            </div>
            <div className="pf-bank-number">{account.account_number}</div>
          </div>
          <div className="pf-bank-body">
            <span className="pf-bank-key">Account Name</span>
            <strong>{account.account_name}</strong>
            <span className="pf-bank-key">Bank Name:</span>
            <strong>{account.bank_name}</strong>
          </div>
        </section>
      ) : (
        <div className="pf-empty">
          <p>You do not have a salary account yet.</p>
          <Link to="/kyc" className="p-btn pf-empty-btn">
            Create salary account
          </Link>
        </div>
      )}
    </ProfileShell>
  )
}

export function ChangePasswordPage() {
  const navigate = useNavigate()
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (newPassword.length < 8) {
      setError('Use at least 8 characters for the new password.')
      return
    }
    setSaving(true)
    try {
      await api.changePassword(currentPassword, newPassword)
      setNotice('Password changed. Use your new password next time you sign in.')
      setCurrentPassword('')
      setNewPassword('')
      window.setTimeout(() => navigate('/profile'), 900)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not change your password.')
    } finally {
      setSaving(false)
    }
  }

  return (
    <ProfileShell title="Password" backTo="/profile">
      {notice ? <div className="pf-banner">{notice}</div> : null}
      {error ? <div className="pf-banner error">{error}</div> : null}
      <form className="pf-form" onSubmit={submit}>
        <label className="pf-field">
          <span>Current Password</span>
          <PasswordInput
            value={currentPassword}
            onChange={setCurrentPassword}
            autoComplete="current-password"
          />
        </label>
        <label className="pf-field">
          <span>New Password</span>
          <PasswordInput value={newPassword} onChange={setNewPassword} autoComplete="new-password" />
        </label>
        <button type="submit" className="p-btn pf-submit" disabled={saving}>
          {saving ? 'Changing…' : 'Change Password'}
        </button>
      </form>
    </ProfileShell>
  )
}

export function NotificationsPage() {
  const { user } = useAuth()
  const [prefs, setPrefs] = useState<NotificationPrefs>({
    email_salary: true,
    email_splits: true,
    email_transfers: true,
    email_receipts: true,
    notify_push: true,
    notify_sms: true,
  })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  useEffect(() => {
    let active = true
    api
      .notifications()
      .then((res) => {
        if (active) setPrefs(res.notifications)
      })
      .catch(() => undefined)
    return () => {
      active = false
    }
  }, [])

  const emailOn = prefs.email_salary && prefs.email_splits && prefs.email_transfers && prefs.email_receipts

  async function savePrefs(next: NotificationPrefs) {
    if (!user?.email_verified) {
      setError('Verify your email to manage notification preferences.')
      return
    }
    const prev = prefs
    setPrefs(next)
    setError('')
    setNotice('')
    setSaving(true)
    try {
      const res = await api.updateNotifications(next)
      setPrefs(res.notifications)
      setNotice('Notification preference saved.')
    } catch (err) {
      setPrefs(prev)
      setError(err instanceof Error ? err.message : 'Could not save notification preferences.')
    } finally {
      setSaving(false)
    }
  }

  function toggleEmail() {
    void savePrefs({
      ...prefs,
      email_salary: !emailOn,
      email_splits: !emailOn,
      email_transfers: !emailOn,
      email_receipts: !emailOn,
    })
  }

  function toggleChannel(key: 'notify_push' | 'notify_sms') {
    void savePrefs({ ...prefs, [key]: !prefs[key] })
  }

  return (
    <ProfileShell title="Notification" backTo="/profile">
      {notice ? <div className="pf-banner">{notice}</div> : null}
      {error ? <div className="pf-banner error">{error}</div> : null}
      <div className="pf-toggle-cards">
        <div className="pf-card pf-toggle-card">
          <span>Push Notification</span>
          <Toggle
            label="Push Notification"
            checked={prefs.notify_push}
            onChange={() => toggleChannel('notify_push')}
            disabled={saving}
          />
        </div>
        <div className="pf-card pf-toggle-card">
          <span>SMS Notification</span>
          <Toggle
            label="SMS Notification"
            checked={prefs.notify_sms}
            onChange={() => toggleChannel('notify_sms')}
            disabled={saving}
          />
        </div>
        <div className="pf-card pf-toggle-card">
          <span>Email Notification</span>
          <Toggle label="Email Notification" checked={emailOn} onChange={toggleEmail} disabled={saving} />
        </div>
      </div>
    </ProfileShell>
  )
}

export function DeviceManagementPage() {
  const { logout } = useAuth()
  const navigate = useNavigate()
  const [deviceName, setDeviceName] = useState('Web Browser')

  useEffect(() => {
    const ua = navigator.userAgent
    if (/iPhone/i.test(ua)) setDeviceName('iPhone')
    else if (/Android/i.test(ua)) setDeviceName('Android Device')
    else if (/Macintosh/i.test(ua)) setDeviceName('Mac')
    else if (/Windows/i.test(ua)) setDeviceName('Windows PC')
  }, [])

  async function logoutAll() {
    if (!window.confirm('Log out all devices?')) return
    await logout()
    navigate('/login')
  }

  return (
    <ProfileShell title="Device Management" backTo="/profile">
      <div className="pf-device-list">
        <article className="pf-card pf-device-card">
          <div className="pf-device-top">
            <span className="pf-device-index">1</span>
            <span className="pf-active-badge">
              <span className="pf-active-dot" /> Active Device
            </span>
          </div>
          <div className="pf-device-top-row">
            <h3>{deviceName}</h3>
            <span className="pf-device-trash" aria-hidden="true">
              <TrashIcon size={18} />
            </span>
          </div>
          <div className="pf-device-meta">
            <span>Current session</span>
            <em>Last seen now</em>
          </div>
        </article>
      </div>

      <button type="button" className="pf-logout-all" onClick={logoutAll}>
        <TrashIcon size={16} />
        Log Out All Devices
      </button>
    </ProfileShell>
  )
}
