import { useState } from 'react'
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth'
import { Button } from '../ui'

const customerNav = [
  { to: '/dashboard', label: 'Overview', icon: '◉' },
  { to: '/wallets', label: 'Wallets', icon: '▤' },
  { to: '/rules', label: 'Split rules', icon: '⇄' },
  { to: '/beneficiaries', label: 'Beneficiaries', icon: '◎' },
  { to: '/activity', label: 'Activity', icon: '≡' },
]

const accountNav = [
  { to: '/onboarding', label: 'Onboarding', icon: '✓' },
  { to: '/settings', label: 'Settings', icon: '⚙' },
]

export function Layout() {
  const { user, isAdmin, logout } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [open, setOpen] = useState(false)

  const nav = isAdmin
    ? [{ to: '/admin', label: 'Admin console', icon: '◈' }]
    : [...customerNav, ...accountNav]

  const initials = (user?.first_name?.[0] ?? user?.email?.[0] ?? '?').toUpperCase()

  async function signOut() {
    await logout()
    navigate('/login')
  }

  return (
    <div className="app-shell">
      <aside className={`sidebar ${open ? 'is-open' : ''}`}>
        <div className="brand">
          <div className="brand-mark">P</div>
          <div>
            <strong>PaySplit</strong>
            <span>Salary automation</span>
          </div>
        </div>

        <nav className="nav">
          {nav.map((item) => (
            <NavLink
              key={item.to}
              to={item.to}
              onClick={() => setOpen(false)}
              className={({ isActive }) => (isActive ? 'nav-link active' : 'nav-link')}
            >
              <span className="nav-icon">{item.icon}</span>
              {item.label}
            </NavLink>
          ))}
        </nav>

        <div className="sidebar-foot">
          <div className="sidebar-user">
            <div className="avatar">{initials}</div>
            <div className="sidebar-user-text">
              <strong>{user?.full_name || user?.email}</strong>
              <span>
                {isAdmin
                  ? 'Administrator'
                  : user?.kyc_status === 'verified' || user?.kyc_status === 'approved'
                    ? 'Verified account'
                    : 'Test account'}
              </span>
            </div>
          </div>
          <Button variant="ghost" className="logout-btn" onClick={signOut}>
            Sign out
          </Button>
        </div>
      </aside>

      <div className="main-shell">
        <header className="topbar">
          <button className="menu-btn" onClick={() => setOpen((v) => !v)} aria-label="Toggle navigation">
            ☰
          </button>
          <div className="test-banner">
            <span className="test-dot" />
            Test mode · Paystack sandbox · Dojah sandbox
          </div>
          <div className="topbar-right">
            <span className="env-pill">live API</span>
            <span className="topbar-email">{user?.email}</span>
          </div>
        </header>
        <main className="content" key={location.pathname}>
          <Outlet />
        </main>
      </div>
    </div>
  )
}
