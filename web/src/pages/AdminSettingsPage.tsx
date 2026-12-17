import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { formatDate } from '../ui'
import { AdminAvatar, AdminBreadcrumb } from '../components/adminUi'

export function AdminSettingsPage() {
  const { user, refreshUser, logout } = useAuth()
  const navigate = useNavigate()
  const [firstName, setFirstName] = useState(user?.first_name ?? '')
  const [lastName, setLastName] = useState(user?.last_name ?? '')
  const [phone, setPhone] = useState(user?.phone ?? '')
  const [profileBusy, setProfileBusy] = useState(false)
  const [profileError, setProfileError] = useState('')
  const [profileNotice, setProfileNotice] = useState('')

  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [pwBusy, setPwBusy] = useState(false)
  const [pwError, setPwError] = useState('')
  const [pwNotice, setPwNotice] = useState('')

  useEffect(() => {
    setFirstName(user?.first_name ?? '')
    setLastName(user?.last_name ?? '')
    setPhone(user?.phone ?? '')
  }, [user])

  async function saveProfile(event: React.FormEvent) {
    event.preventDefault()
    setProfileError('')
    setProfileNotice('')
    if (!firstName.trim() || !lastName.trim()) {
      setProfileError('Enter both first name and last name.')
      return
    }
    setProfileBusy(true)
    try {
      await api.adminUpdateProfile({
        first_name: firstName.trim(),
        last_name: lastName.trim(),
        phone: phone.trim(),
      })
      await refreshUser()
      setProfileNotice('Profile saved.')
    } catch (err) {
      setProfileError(err instanceof Error ? err.message : 'Could not save the profile.')
    } finally {
      setProfileBusy(false)
    }
  }

  async function changePassword(event: React.FormEvent) {
    event.preventDefault()
    setPwError('')
    setPwNotice('')
    if (newPassword.length < 8) {
      setPwError('Use at least 8 characters for the new password.')
      return
    }
    if (newPassword !== confirm) {
      setPwError('The passwords do not match.')
      return
    }
    setPwBusy(true)
    try {
      await api.adminChangePassword(currentPassword, newPassword)
      setCurrentPassword('')
      setNewPassword('')
      setConfirm('')
      setPwNotice('Password changed.')
    } catch (err) {
      setPwError(err instanceof Error ? err.message : 'Could not change the password.')
    } finally {
      setPwBusy(false)
    }
  }

  async function signOut() {
    await logout()
    navigate('/admin/login', { replace: true })
  }

  const name = user?.full_name || `${user?.first_name ?? ''} ${user?.last_name ?? ''}`.trim() || 'Admin'

  return (
    <div className="adm-page">
      <div className="adm-page-title">
        <h1>Setting</h1>
        <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/admin' }, { label: 'Setting' }]} />
      </div>

      <div className="adm-settings-grid">
        <aside className="adm-panel pad adm-settings-side">
          <div className="adm-settings-user">
            <AdminAvatar name={user?.full_name} email={user?.email} size="lg" />
            <div>
              <strong>{name}</strong>
              <span>{user?.role === 'admin' ? 'Super Admin' : 'Admin'}</span>
            </div>
          </div>
          <div className="adm-settings-meta">
            <div>
              <span>Account ID:</span>
              <strong>{user?.email}</strong>
            </div>
            <div>
              <span>Created:</span>
              <strong>{formatDate(user?.created_at)}</strong>
            </div>
          </div>
          <button type="button" className="adm-btn outline block" onClick={() => void signOut()}>
            Sign Out
          </button>
        </aside>

        <div className="adm-stack">
          <section className="adm-panel pad">
            <h2 className="adm-section-h">Personal details</h2>
            {profileNotice ? <div className="adm-alert success">{profileNotice}</div> : null}
            {profileError ? <div className="adm-alert danger">{profileError}</div> : null}
            <form onSubmit={saveProfile} className="adm-form-stack">
              <div className="adm-field-grid two">
                <label className="adm-field">
                  <span>First name</span>
                  <input value={firstName} onChange={(e) => setFirstName(e.target.value)} placeholder="First name" required />
                </label>
                <label className="adm-field">
                  <span>Last name</span>
                  <input value={lastName} onChange={(e) => setLastName(e.target.value)} placeholder="Last name" required />
                </label>
                <label className="adm-field">
                  <span>Email address</span>
                  <input value={user?.email ?? ''} disabled readOnly />
                </label>
                <label className="adm-field">
                  <span>Phone Number</span>
                  <input
                    value={phone}
                    onChange={(e) => setPhone(e.target.value)}
                    placeholder="+234 800 000 0000"
                    inputMode="tel"
                  />
                </label>
              </div>
              <div className="adm-form-actions">
                <button type="submit" className="adm-btn primary" disabled={profileBusy}>
                  {profileBusy ? 'Saving…' : 'Save changes'}
                </button>
              </div>
            </form>
          </section>

          <section className="adm-panel pad">
            <h2 className="adm-section-h">Security</h2>
            {pwNotice ? <div className="adm-alert success">{pwNotice}</div> : null}
            {pwError ? <div className="adm-alert danger">{pwError}</div> : null}
            <form onSubmit={changePassword} className="adm-form-stack">
              <div className="adm-subhead">
                <strong>Password</strong>
                <span>Use at least 8 characters.</span>
              </div>
              <label className="adm-field">
                <span>Current Password</span>
                <input
                  type="password"
                  autoComplete="current-password"
                  value={currentPassword}
                  onChange={(e) => setCurrentPassword(e.target.value)}
                  placeholder="Enter current password"
                  required
                />
              </label>
              <div className="adm-field-grid two">
                <label className="adm-field">
                  <span>New Password</span>
                  <input
                    type="password"
                    autoComplete="new-password"
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    placeholder="Enter new password"
                    required
                  />
                </label>
                <label className="adm-field">
                  <span>Confirm New Password</span>
                  <input
                    type="password"
                    autoComplete="new-password"
                    value={confirm}
                    onChange={(e) => setConfirm(e.target.value)}
                    placeholder="Re-enter new password"
                    required
                  />
                </label>
              </div>
              <div className="adm-form-actions">
                <button type="submit" className="adm-btn outline" disabled={pwBusy}>
                  {pwBusy ? 'Changing…' : 'Change password'}
                </button>
              </div>
            </form>
          </section>
        </div>
      </div>
    </div>
  )
}
