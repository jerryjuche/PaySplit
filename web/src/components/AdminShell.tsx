import { useEffect, useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { LiveToasts } from '../live'
import type { AdminOverview, AdminUserListItem } from '../types'
import {
  AdminLogoMark,
  IconBell,
  IconChevronDown,
  IconClose,
  IconLogout,
  IconSearch,
  IconSettings,
} from './AdminIcons'

const adminNav = [
  { to: '/admin', label: 'Overview', end: true },
  { to: '/admin/users', label: 'Manage Users', end: false },
  { to: '/admin/settings', label: 'Settings', end: false },
  { to: '/admin/operations', label: 'Operations', end: false },
]

function initials(name?: string, email?: string) {
  const source = (name || email || '?').trim()
  const parts = source.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase()
  return source.slice(0, 1).toUpperCase()
}

export function AdminShell() {
  const { user, logout, refreshUser } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchOpen, setSearchOpen] = useState(false)
  const [searchText, setSearchText] = useState('')
  const [results, setResults] = useState<AdminUserListItem[]>([])
  const [searching, setSearching] = useState(false)
  const [bellOpen, setBellOpen] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  const [overview, setOverview] = useState<AdminOverview | null>(null)
  const headerRef = useRef<HTMLElement>(null)
  const searchInputRef = useRef<HTMLInputElement>(null)

  const displayName = user?.full_name || user?.first_name || user?.email || 'Admin'
  const firstName = user?.first_name || displayName.split(' ')[0]

  useEffect(() => {
    setSearchOpen(false)
    setBellOpen(false)
    setMenuOpen(false)
  }, [location.pathname])

  useEffect(() => {
    function onDown(event: MouseEvent) {
      if (headerRef.current && !headerRef.current.contains(event.target as Node)) {
        setSearchOpen(false)
        setBellOpen(false)
        setMenuOpen(false)
      }
    }
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setSearchOpen(false)
        setBellOpen(false)
        setMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [])

  useEffect(() => {
    if (!searchOpen) return
    const timer = window.setTimeout(() => void searchInputRef.current?.focus(), 30)
    return () => window.clearTimeout(timer)
  }, [searchOpen])

  useEffect(() => {
    if (!searchOpen) return
    const q = searchText.trim()
    if (!q) {
      setResults([])
      setSearching(false)
      return
    }
    let active = true
    setSearching(true)
    const timer = window.setTimeout(async () => {
      try {
        const res = await api.adminUsers({ q, limit: 6 })
        if (active) setResults(res.users)
      } catch {
        if (active) setResults([])
      } finally {
        if (active) setSearching(false)
      }
    }, 250)
    return () => {
      active = false
      window.clearTimeout(timer)
    }
  }, [searchText, searchOpen])

  async function toggleBell() {
    const next = !bellOpen
    setBellOpen(next)
    setMenuOpen(false)
    setSearchOpen(false)
    if (next) {
      try {
        const res = await api.adminOverview()
        setOverview(res.overview)
      } catch {
        setOverview(null)
      }
    }
  }

  async function signOut() {
    await logout()
    navigate('/admin/login', { replace: true })
  }

  function submitSearch(event: React.FormEvent) {
    event.preventDefault()
    const q = searchText.trim()
    setSearchOpen(false)
    navigate(q ? `/admin/users?q=${encodeURIComponent(q)}` : '/admin/users')
  }

  if (user?.must_change_password) {
    return <AdminForcePassword onChanged={async () => { await refreshUser() }} />
  }

  return (
    <div className="adm-app">
      <header className="adm-topbar" ref={headerRef}>
        <div className="adm-topbar-inner">
          <Link to="/admin" className="adm-brand" aria-label="PaySplit admin home">
            <AdminLogoMark size={30} />
            <span>Paysplit</span>
          </Link>

          <nav className="adm-nav" aria-label="Admin sections">
            {adminNav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) => (isActive ? 'adm-nav-link active' : 'adm-nav-link')}
              >
                {item.label}
              </NavLink>
            ))}
          </nav>

          <div className="adm-topbar-right">
            <button
              type="button"
              className={`adm-icon-btn ${searchOpen ? 'active' : ''}`}
              aria-label="Search users"
              aria-expanded={searchOpen}
              onClick={() => {
                setSearchOpen((v) => !v)
                setBellOpen(false)
                setMenuOpen(false)
              }}
            >
              <IconSearch size={18} />
            </button>
            <div className="adm-pop-anchor">
              <button
                type="button"
                className={`adm-icon-btn ${bellOpen ? 'active' : ''}`}
                aria-label="Notifications"
                aria-expanded={bellOpen}
                onClick={() => void toggleBell()}
              >
                <IconBell size={18} />
                {overview && overview.unverified_users > 0 ? <span className="adm-bell-dot" /> : null}
              </button>
              {bellOpen ? (
                <div className="adm-popover adm-bell-pop" role="dialog" aria-label="Admin alerts">
                  <div className="adm-pop-title">Needs attention</div>
                  {overview ? (
                    <>
                      <Link to="/admin/users?filter=unverified" className="adm-pop-row">
                        <span>Pending verification</span>
                        <strong>{overview.unverified_users}</strong>
                      </Link>
                      <Link to="/admin/users?filter=verified" className="adm-pop-row">
                        <span>Verified users</span>
                        <strong>{overview.verified_users}</strong>
                      </Link>
                    </>
                  ) : (
                    <div className="adm-pop-empty">Could not load alerts.</div>
                  )}
                  <Link to="/admin/operations" className="adm-pop-row adm-pop-link">
                    Payouts &amp; split runs
                  </Link>
                </div>
              ) : null}
            </div>

            <div className="adm-pop-anchor">
              <button
                type="button"
                className="adm-profile-chip"
                aria-haspopup="menu"
                aria-expanded={menuOpen}
                onClick={() => {
                  setMenuOpen((v) => !v)
                  setBellOpen(false)
                  setSearchOpen(false)
                }}
              >
                <span className="adm-avatar">{initials(user?.full_name, user?.email)}</span>
                <span className="adm-profile-name">{firstName}</span>
                <IconChevronDown size={14} />
              </button>
              {menuOpen ? (
                <div className="adm-popover adm-menu" role="menu">
                  <div className="adm-menu-head">
                    <strong>{displayName}</strong>
                    <span>{user?.email}</span>
                    <em>Administrator</em>
                  </div>
                  <Link to="/admin/settings" className="adm-menu-item" role="menuitem">
                    <IconSettings size={16} />
                    Settings
                  </Link>
                  <button type="button" className="adm-menu-item danger" role="menuitem" onClick={() => void signOut()}>
                    <IconLogout size={16} />
                    Sign Out
                  </button>
                </div>
              ) : null}
            </div>
          </div>

          {searchOpen ? (
            <div className="adm-search-panel">
              <form className="adm-search-form" onSubmit={submitSearch}>
                <IconSearch size={17} />
                <input
                  ref={searchInputRef}
                  type="search"
                  value={searchText}
                  placeholder="Search users by name or email…"
                  aria-label="Search users"
                  onChange={(e) => setSearchText(e.target.value)}
                />
                <button type="button" className="adm-search-close" aria-label="Close search" onClick={() => setSearchOpen(false)}>
                  <IconClose size={16} />
                </button>
              </form>
              {searchText.trim() ? (
                <div className="adm-search-results">
                  {searching ? <div className="adm-pop-empty">Searching…</div> : null}
                  {!searching && results.length === 0 ? (
                    <div className="adm-pop-empty">No users match that search.</div>
                  ) : null}
                  {results.map((item) => (
                    <Link
                      key={item.user.id}
                      to={`/admin/users/${item.user.id}`}
                      className="adm-search-row"
                      onClick={() => setSearchOpen(false)}
                    >
                      <span className="adm-avatar small">{initials(item.user.full_name, item.user.email)}</span>
                      <span className="adm-search-row-text">
                        <strong>{item.user.full_name || 'Unnamed'}</strong>
                        <em>{item.user.email}</em>
                      </span>
                      <span className="adm-search-row-status">{item.user.kyc_status === 'approved' ? 'Verified' : 'Pending'}</span>
                    </Link>
                  ))}
                  <button type="submit" className="adm-search-all" onClick={submitSearch}>
                    View all results for “{searchText.trim()}”
                  </button>
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      </header>

      <main className="adm-main">
        <div key={location.pathname} className="route-enter">
          <Outlet />
        </div>
      </main>
      <LiveToasts />
    </div>
  )
}

function AdminForcePassword({ onChanged }: { onChanged: () => Promise<void> }) {
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    if (newPassword.length < 8) {
      setError('Use at least 8 characters for the new password.')
      return
    }
    if (newPassword !== confirm) {
      setError('The passwords do not match.')
      return
    }
    setBusy(true)
    try {
      await api.adminChangePassword(currentPassword, newPassword)
      await onChanged()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not change the password.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="adm-force-wrap">
      <div className="adm-card adm-force-card">
        <h1>Change your password</h1>
        <p className="adm-muted">
          Your admin account uses a seeded password. Set a new password to open the console.
        </p>
        {error ? <div className="adm-alert danger">{error}</div> : null}
        <form onSubmit={submit} className="adm-form-stack">
          <label className="adm-field">
            <span>Current password</span>
            <input
              type="password"
              autoComplete="current-password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              required
            />
          </label>
          <label className="adm-field">
            <span>New password</span>
            <input
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
          </label>
          <label className="adm-field">
            <span>Confirm new password</span>
            <input
              type="password"
              autoComplete="new-password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              required
            />
          </label>
          <button type="submit" className="adm-btn primary" disabled={busy}>
            {busy ? 'Saving…' : 'Save password'}
          </button>
        </form>
      </div>
    </div>
  )
}
