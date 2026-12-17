import { useEffect, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Dashboard } from '../types'
import { BellIcon, ChevronRightIcon, CopyIcon } from '../components/ProfileIcons'
import {
  Alert,
  Loading,
  StatusBadge,
  formatDate,
  formatDateTime,
  koboToNaira,
  titleCase,
} from '../ui'

const nextSteps: Record<string, { title: string; body: string; cta: string; to: string }> = {
  verify_email: {
    title: 'Verify your email',
    body: 'Confirm your email address to unlock profile changes, rules and transfers.',
    cta: 'Verify email',
    to: '/verify',
  },
  complete_profile: {
    title: 'Complete your profile',
    body: 'Add your phone number and country so PaySplit can start identity verification.',
    cta: 'Complete profile',
    to: '/kyc',
  },
  verify_identity: {
    title: 'Verify your identity',
    body: 'Complete your BVN or NIN check, then the face check, before receiving salary.',
    cta: 'Start verification',
    to: '/kyc',
  },
  create_salary_account: {
    title: 'Create your salary account',
    body: 'Add your BVN or NIN to open your dedicated account number for salary payments.',
    cta: 'Add BVN or NIN',
    to: '/kyc',
  },
  create_split_rules: {
    title: 'Plan your first split',
    body: 'Tell PaySplit where each part of your salary should go on payday.',
    cta: 'Create split rules',
    to: '/rules',
  },
}

function initials(name: string) {
  return (name.trim()[0] ?? 'P').toUpperCase()
}

function HomeNavIcon({ name, active }: { name: 'home' | 'history' | 'wallet' | 'rules'; active?: boolean }) {
  const color = active ? '#34a7f5' : '#6b7280'
  if (name === 'home') {
    return (
      <svg width="20" height="20" viewBox="0 0 24 24" fill={active ? color : 'none'} stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <path d="M3 10.5 12 3l9 7.5" />
        <path d="M5 9.5V21h14V9.5" />
      </svg>
    )
  }
  if (name === 'history') {
    return (
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <circle cx="12" cy="12" r="8" />
        <path d="M12 7v5l3 2" />
      </svg>
    )
  }
  if (name === 'wallet') {
    return (
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
        <rect x="3" y="6" width="18" height="13" rx="2.5" />
        <path d="M3 10h18" />
        <circle cx="16.5" cy="14.5" r="1" fill={color} stroke="none" />
      </svg>
    )
  }
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke={color} strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
      <path d="M4 7h6v4H4zM14 13h6v4h-6z" />
      <path d="M10 9h2a2 2 0 0 1 2 2v2M14 15h-2a2 2 0 0 1-2-2v-2" />
    </svg>
  )
}

export function DashboardPage() {
  const [data, setData] = useState<Dashboard | null>(null)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)
  const navigate = useNavigate()
  const location = useLocation()
  const notice = (location.state as { notice?: string } | null)?.notice

  async function refresh() {
    try {
      const res = await api.dashboard()
      setData(res.dashboard)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load your dashboard.')
    }
  }

  useEffect(() => {
    void refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent(() => {
    void refresh()
  })

  async function copyAccount() {
    if (!data?.virtual_account) return
    await navigator.clipboard.writeText(data.virtual_account.account_number)
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1800)
  }

  if (error) {
    return (
      <div className="home-stage">
        <div className="home-frame">
          <Alert tone="danger">{error}</Alert>
          <Link to="/dashboard" className="p-btn">Try again</Link>
        </div>
      </div>
    )
  }
  if (!data) {
    return (
      <div className="home-stage">
        <div className="home-frame">
          <Loading label="Loading your overview…" />
        </div>
      </div>
    )
  }

  const step = nextSteps[data.next_step]
  const fullName = data.virtual_account?.account_name || ''
  const firstName = fullName.split(' ')[0] ?? ''
  const today = new Date().toLocaleDateString('en-US', {
    weekday: 'long',
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  })
  const latestTx = data.recent_transactions[0]
  const notificationText = latestTx
    ? `${titleCase(latestTx.type)} of ${koboToNaira(latestTx.amount_kobo)}${latestTx.status ? ` · ${titleCase(latestTx.status)}` : ''}.`
    : 'Your salary, splits and transfers will appear here.'
  const remainder = Math.max(data.salary_balance_kobo, 0)
  const percentLeft =
    data.total_salary_received_kobo > 0
      ? Math.min(100, Math.max(0, Math.round((remainder / data.total_salary_received_kobo) * 100)))
      : 0
  const bankName = data.virtual_account?.bank_name || 'your bank'

  return (
    <div className="home-stage">
      <div className="home-frame">
        <div className="home-hero">
          <div className="home-hero-top">
            <Link to="/profile" className="home-avatar" aria-label="Open profile">
              {initials(fullName)}
            </Link>
            <div className="home-greeting">
              <strong>{firstName ? `Hello, ${firstName}!` : 'Hello!'}</strong>
              <span>{today}</span>
            </div>
            <Link to="/profile/notifications" className="home-bell" aria-label="Notification preferences">
              <BellIcon size={20} />
            </Link>
          </div>

          <div className="home-notification">
            <div className="home-notification-head">
              <span className="home-notification-title">
                <BellIcon size={16} /> Notification
              </span>
              <Link to="/activity" className="home-view-link">
                View <ChevronRightIcon size={15} />
              </Link>
            </div>
            <p>{notificationText}</p>
            <div className="home-dots">
              <span className="on" />
              <span />
              <span />
            </div>
          </div>
        </div>

        <div className="home-sheet">
          {notice ? <Alert tone="success">{notice}</Alert> : null}
          {step ? (
            <div className="home-next-step">
              <div>
                <span className="eyebrow">Next step</span>
                <strong>{step.title}</strong>
                <p>{step.body}</p>
              </div>
              <Link to={step.to} className="home-next-link">
                {step.cta} →
              </Link>
            </div>
          ) : null}
          {data.salary_awaited ? (
            <Alert tone="warning">
              Your expected payday has passed and no salary has landed this month. Share your salary account with your
              employer.
            </Alert>
          ) : null}

          <section className="home-balance-card">
            <div className="home-balance-head">
              <span>Unallocated Balance</span>
              <Link to="/rules" className="home-configure-link">
                Configure <ChevronRightIcon size={15} />
              </Link>
            </div>
            <div className="home-balance-amount">{koboToNaira(data.salary_balance_kobo)}</div>
            <div className="home-balance-note">Direct deposit via {bankName}</div>
          </section>

          <div className="home-page-dots">
            <span className="on" />
            <span />
            <span />
            <span />
          </div>

          <section className="home-partition-card">
            <div className="home-partition-head">
              <h2>Salary Partition</h2>
              <Link to="/rules" className="home-configure-link">
                See Rules <ChevronRightIcon size={15} />
              </Link>
            </div>
            <div className="home-donut-wrap">
              <div
                className="home-donut"
                style={{
                  background: `conic-gradient(#34a7f5 0 ${percentLeft}%, #111827 ${percentLeft}% 100%)`,
                }}
              >
                <div className="home-donut-inner">
                  <span>Spend Account Remainder</span>
                  <strong>{koboToNaira(remainder)}</strong>
                  <em>{percentLeft}% Left for Living</em>
                </div>
              </div>
            </div>
          </section>

          <section className="home-section-card">
            <div className="home-section-head">
              <h2>Salary account</h2>
              {data.virtual_account ? <StatusBadge status={data.virtual_account.status} /> : null}
            </div>
            {data.virtual_account ? (
              <div className="home-account-box">
                <div>
                  <span className="home-mini-label">Account number</span>
                  <strong className="home-account-number">{data.virtual_account.account_number}</strong>
                  <span className="home-account-meta">
                    {data.virtual_account.bank_name} · {data.virtual_account.account_name}
                  </span>
                </div>
                <button type="button" className="pf-copy-btn" aria-label="Copy account number" onClick={copyAccount}>
                  <CopyIcon size={18} />
                </button>
              </div>
            ) : (
              <div className="home-empty">
                <p>No salary account yet. Add your BVN or NIN after KYC approval.</p>
                <Link to="/kyc" className="home-inline-link">
                  Add BVN or NIN →
                </Link>
              </div>
            )}
            {copied ? <span className="home-copied">Copied</span> : null}
          </section>

          <section className="home-section-card">
            <div className="home-section-head">
              <h2>Wallets</h2>
              <Link to="/wallets" className="home-configure-link">
                Manage <ChevronRightIcon size={15} />
              </Link>
            </div>
            {data.wallets.length === 0 ? (
              <div className="home-empty">
                <p>No wallets yet. Wallets hold money for a goal.</p>
                <Link to="/wallets" className="home-inline-link">
                  Create a wallet →
                </Link>
              </div>
            ) : (
              <div className="wallet-list">
                {data.wallets.slice(0, 4).map((wallet) => (
                  <div className="wallet-row" key={wallet.id}>
                    <div className="wallet-icon">{wallet.name.slice(0, 1).toUpperCase()}</div>
                    <div className="grow">
                      <strong>{wallet.name}</strong>
                      <span className="muted">{titleCase(wallet.category)}</span>
                    </div>
                    <div className="right">
                      <strong>{koboToNaira(wallet.balance_kobo)}</strong>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>

          <section className="home-section-card">
            <div className="home-section-head">
              <h2>Recent activity</h2>
              <Link to="/activity" className="home-configure-link">
                See all <ChevronRightIcon size={15} />
              </Link>
            </div>
            {data.recent_runs.length === 0 && data.recent_transactions.length === 0 ? (
              <div className="home-empty">
                <p>No split runs yet. Your first split will appear here after payday.</p>
              </div>
            ) : (
              <div className="timeline">
                {data.recent_runs.slice(0, 3).map((run) => (
                  <Link to={`/activity?run=${run.id}`} className="timeline-item" key={run.id}>
                    <span className={`timeline-dot tone-${run.status}`} />
                    <div className="grow">
                      <strong>{koboToNaira(run.allocated_kobo)} allocated</strong>
                      <span className="muted">{formatDateTime(run.created_at)}</span>
                    </div>
                    <StatusBadge status={run.status} />
                  </Link>
                ))}
                {data.recent_runs.length === 0
                  ? data.recent_transactions.slice(0, 4).map((tx) => (
                      <div className="timeline-item" key={tx.id}>
                        <span className={`timeline-dot tone-${tx.status}`} />
                        <div className="grow">
                          <strong>
                            {titleCase(tx.type)} · {koboToNaira(tx.amount_kobo)}
                          </strong>
                          <span className="muted">{formatDate(tx.created_at)}</span>
                        </div>
                        <StatusBadge status={tx.status} />
                      </div>
                    ))
                  : null}
              </div>
            )}
          </section>
        </div>

        <nav className="home-bottom-nav" aria-label="Main navigation">
          <Link to="/dashboard" className="home-nav-item active">
            <HomeNavIcon name="home" active />
            <span>Home</span>
          </Link>
          <Link to="/activity" className="home-nav-item">
            <HomeNavIcon name="history" />
            <span>History</span>
          </Link>
          <Link to="/wallets" className="home-nav-item">
            <HomeNavIcon name="wallet" />
            <span>Wallet</span>
          </Link>
          <Link to="/rules" className="home-nav-item">
            <HomeNavIcon name="rules" />
            <span>Split Rules</span>
          </Link>
        </nav>
      </div>
    </div>
  )
}
