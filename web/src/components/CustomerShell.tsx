import { useEffect, useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import { LiveToasts } from '../live'
import type { Dashboard, SplitRule, Transaction, Wallet } from '../types'
import { formatDate, koboToNaira, titleCase } from '../ui'
import {
  AdminLogoMark,
  IconBell,
  IconChevronDown,
  IconClose,
  IconLogout,
  IconSearch,
  IconSettings,
  IconWallet,
} from './AdminIcons'

const customerNav = [
  { to: '/dashboard', label: 'Dashboard' },
  { to: '/activity', label: 'Transactions' },
  { to: '/wallets', label: 'My Wallet' },
  { to: '/rules', label: 'Split Rules' },
]

function initials(name?: string, email?: string) {
  const source = (name || email || '?').trim()
  const parts = source.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase()
  return source.slice(0, 2).toUpperCase()
}

export function CustomerShell() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [searchOpen, setSearchOpen] = useState(false)
  const [searchText, setSearchText] = useState('')
  const [txResults, setTxResults] = useState<Transaction[]>([])
  const [walletResults, setWalletResults] = useState<Wallet[]>([])
  const [ruleResults, setRuleResults] = useState<SplitRule[]>([])
  const [searching, setSearching] = useState(false)
  const [bellOpen, setBellOpen] = useState(false)
  const [menuOpen, setMenuOpen] = useState(false)
  const [notifications, setNotifications] = useState<Dashboard['notifications']>([])
  const [notifLoading, setNotifLoading] = useState(false)
  const headerRef = useRef<HTMLElement>(null)
  const searchInputRef = useRef<HTMLInputElement>(null)

  const displayName = user?.full_name || user?.first_name || user?.email || 'Account'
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
      setTxResults([])
      setWalletResults([])
      setRuleResults([])
      return
    }
    let active = true
    setSearching(true)
    const timer = window.setTimeout(async () => {
      try {
        const [txRes, walletsRes, rulesRes] = await Promise.all([
          api.transactions({ q, limit: 5 }).catch(() => ({ transactions: [] as Transaction[] })),
          api.wallets().catch(() => ({ wallets: [] as Wallet[] })),
          api.rules().catch(() => ({ rules: [] as SplitRule[] })),
        ])
        if (!active) return
        const lower = q.toLowerCase()
        setTxResults(txRes.transactions.slice(0, 5))
        setWalletResults(walletsRes.wallets.filter((w) => w.name.toLowerCase().includes(lower)).slice(0, 4))
        setRuleResults(rulesRes.rules.filter((r) => r.name.toLowerCase().includes(lower)).slice(0, 4))
      } catch {
        if (active) {
          setTxResults([])
          setWalletResults([])
          setRuleResults([])
        }
      } finally {
        if (active) setSearching(false)
      }
    }, 300)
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
    if (next && notifications.length === 0) {
      setNotifLoading(true)
      try {
        const res = await api.dashboard()
        setNotifications(res.dashboard.notifications ?? [])
      } catch {
        setNotifications([])
      } finally {
        setNotifLoading(false)
      }
    }
  }

  async function signOut() {
    await logout()
    navigate('/login', { replace: true })
  }

  function submitSearch(event: React.FormEvent) {
    event.preventDefault()
    setSearchOpen(false)
  }

  const hasResults = txResults.length > 0 || walletResults.length > 0 || ruleResults.length > 0

  return (
    <div className="c-app">
      <header className="adm-topbar c-topbar" ref={headerRef}>
        <div className="adm-topbar-inner">
          <Link to="/dashboard" className="adm-brand" aria-label="PaySplit home">
            <AdminLogoMark size={30} />
            <span>Paysplit</span>
          </Link>

          <nav className="adm-nav c-nav" aria-label="Main navigation">
            {customerNav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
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
              aria-label="Search"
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
              </button>
              {bellOpen ? (
                <div className="adm-popover c-notif-pop" role="dialog" aria-label="Notifications">
                  <div className="adm-pop-title">Notifications</div>
                  {notifLoading ? (
                    <div className="adm-pop-empty">Loading…</div>
                  ) : notifications.length === 0 ? (
                    <div className="adm-pop-empty">No notifications yet.</div>
                  ) : (
                    notifications.slice(0, 5).map((note) => (
                      <div key={note.id} className="c-notif-row">
                        <strong>{note.title}</strong>
                        <span>{note.body}</span>
                        <em>{formatDate(note.created_at)}</em>
                      </div>
                    ))
                  )}
                  <Link to="/profile/notifications" className="adm-pop-row adm-pop-link">
                    Notification settings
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
                    <em>{user?.kyc_status === 'approved' ? 'Verified account' : 'Customer'}</em>
                  </div>
                  <Link to="/profile" className="adm-menu-item" role="menuitem">
                    <IconWallet size={16} />
                    Profile &amp; Settings
                  </Link>
                  <Link to="/settings" className="adm-menu-item" role="menuitem">
                    <IconSettings size={16} />
                    Account settings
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
                  placeholder="Search transactions, wallets and rules…"
                  aria-label="Search"
                  onChange={(e) => setSearchText(e.target.value)}
                />
                <button type="button" className="adm-search-close" aria-label="Close search" onClick={() => setSearchOpen(false)}>
                  <IconClose size={16} />
                </button>
              </form>
              {searchText.trim() ? (
                <div className="adm-search-results">
                  {searching ? <div className="adm-pop-empty">Searching…</div> : null}
                  {!searching && !hasResults ? <div className="adm-pop-empty">No results for that search.</div> : null}
                  {walletResults.map((wallet) => (
                    <Link key={wallet.id} to="/wallets" className="adm-search-row" onClick={() => setSearchOpen(false)}>
                      <span className="adm-search-row-text">
                        <strong>{wallet.name}</strong>
                        <em>Wallet · {titleCase(wallet.category)}</em>
                      </span>
                      <span className="adm-search-row-status">{koboToNaira(wallet.balance_kobo)}</span>
                    </Link>
                  ))}
                  {ruleResults.map((rule) => (
                    <Link key={rule.id} to="/rules" className="adm-search-row" onClick={() => setSearchOpen(false)}>
                      <span className="adm-search-row-text">
                        <strong>{rule.name}</strong>
                        <em>Split rule · {titleCase(rule.destination)}</em>
                      </span>
                      <span className="adm-search-row-status">{titleCase(rule.status)}</span>
                    </Link>
                  ))}
                  {txResults.map((tx) => (
                    <Link
                      key={tx.id}
                      to={`/activity?tx=${tx.id}`}
                      className="adm-search-row"
                      onClick={() => setSearchOpen(false)}
                    >
                      <span className="adm-search-row-text">
                        <strong>{tx.memo || titleCase(tx.type)}</strong>
                        <em>Transaction · {tx.reference}</em>
                      </span>
                      <span className="adm-search-row-status">{koboToNaira(tx.amount_kobo)}</span>
                    </Link>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      </header>

      <main className="c-main">
        <Outlet />
      </main>

      <nav className="c-bottom-nav" aria-label="Mobile navigation">
        {customerNav.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) => (isActive ? 'c-bottom-nav-item active' : 'c-bottom-nav-item')}
          >
            <span className="c-bottom-nav-icon" aria-hidden="true">
              {item.label === 'Dashboard' ? (
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round"><path d="M3 11.5 12 4l9 7.5" /><path d="M5 10v9a1 1 0 0 0 1 1h3v-6h6v6h3a1 1 0 0 0 1-1v-9" /></svg>
              ) : item.label === 'Transactions' ? (
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round"><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></svg>
              ) : item.label === 'My Wallet' ? (
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round"><rect x="3" y="6" width="18" height="13" rx="2" /><path d="M3 10h18" /><circle cx="17" cy="15" r="1.2" fill="currentColor" /></svg>
              ) : (
                <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.9" strokeLinecap="round" strokeLinejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2" /><circle cx="9" cy="7" r="4" /><path d="M22 21v-2a4 4 0 0 0-3-3.87" /><path d="M16 3.13a4 4 0 0 1 0 7.75" /></svg>
              )}
            </span>
            <span className="c-bottom-nav-label">
              {item.label === 'Dashboard'
                ? 'Home'
                : item.label === 'Transactions'
                  ? 'History'
                  : item.label === 'My Wallet'
                    ? 'Wallet'
                    : item.label}
            </span>
          </NavLink>
        ))}
      </nav>

      <LiveToasts />
    </div>
  )
}
