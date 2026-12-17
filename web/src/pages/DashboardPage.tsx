import { useEffect, useRef, useState } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { CashflowMonth, Dashboard } from '../types'
import { BellIcon, ChevronRightIcon, CopyIcon } from '../components/ProfileIcons'
import { Alert, Loading, koboToNaira } from '../ui'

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
    cta: 'Configure salary',
    to: '/salary-partitions',
  },
}

function initials(name: string) {
  return (name.trim()[0] ?? 'P').toUpperCase()
}

function shortDate(value?: string) {
  if (!value) return '—'
  const date = new Date(value.length === 10 ? `${value}T00:00:00` : value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

function monthLabel(month: string) {
  const date = new Date(`${month}-01T00:00:00`)
  if (Number.isNaN(date.getTime())) return month
  return date.toLocaleDateString('en-US', { month: 'short', year: '2-digit' })
}

function compactNaira(kobo: number) {
  const naira = kobo / 100
  if (naira >= 1_000_000) return `₦${(naira / 1_000_000).toFixed(1)}m`
  if (naira >= 1_000) return `₦${Math.round(naira / 1_000)}k`
  return `₦${Math.round(naira)}`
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

function PartitionDonut({
  savings,
  transfers,
  total,
  remainder,
  percentLeft,
}: {
  savings: number
  transfers: number
  total: number
  remainder: number
  percentLeft: number
}) {
  const radius = 82
  const circumference = 2 * Math.PI * radius
  const savingsLen = total > 0 ? Math.min(1, savings / total) * circumference : 0
  const transfersLen = total > 0 ? Math.min(1, transfers / total) * circumference : 0
  const gap = total > 0 ? 12 : 0
  return (
    <div className="home-donut">
      <svg viewBox="0 0 200 200" className="home-donut-svg" aria-hidden="true">
        <circle cx="100" cy="100" r={radius} fill="none" stroke="#eef1f5" strokeWidth="13" />
        {savingsLen > gap ? (
          <circle
            cx="100"
            cy="100"
            r={radius}
            fill="none"
            stroke="#34a7f5"
            strokeWidth="13"
            strokeLinecap="round"
            strokeDasharray={`${savingsLen - gap} ${circumference}`}
            transform="rotate(-90 100 100)"
          />
        ) : null}
        {transfersLen > gap ? (
          <circle
            cx="100"
            cy="100"
            r={radius}
            fill="none"
            stroke="#111827"
            strokeWidth="13"
            strokeLinecap="round"
            strokeDasharray={`${transfersLen - gap} ${circumference}`}
            strokeDashoffset={-(savingsLen + gap)}
            transform="rotate(-90 100 100)"
          />
        ) : null}
      </svg>
      <div className="home-donut-inner">
        <span>Spend Account Remainder</span>
        <strong>{koboToNaira(remainder)}</strong>
        <em>{percentLeft}% Left for Living</em>
      </div>
    </div>
  )
}

function CashflowChart({ months }: { months: CashflowMonth[] }) {
  const width = 320
  const height = 168
  const left = 34
  const right = 8
  const top = 12
  const baseline = 132
  const plotHeight = baseline - top
  const plotWidth = width - left - right
  const maxValue = Math.max(...months.map((m) => Math.max(m.savings_kobo, m.transfers_kobo)), 1)
  const slot = plotWidth / months.length
  const barWidth = Math.min(13, slot / 3.4)
  const label = (value: number) => compactNaira(value)

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="home-chart-svg" role="img" aria-label="Monthly savings and transfer allocations">
      {[0, 0.5, 1].map((part) => {
        const y = baseline - plotHeight * part
        return (
          <g key={part}>
            <line x1={left} y1={y} x2={width - right} y2={y} stroke={part === 0 ? '#c8d0da' : '#eef1f5'} strokeDasharray={part === 0 ? '4 4' : undefined} strokeWidth="1" />
            <text x={left - 6} y={y + 3} textAnchor="end" fontSize="8.5" fill="#8a93a1">
              {label(maxValue * part)}
            </text>
          </g>
        )
      })}
      {months.map((month, index) => {
        const center = left + slot * index + slot / 2
        const savingsHeight = (month.savings_kobo / maxValue) * plotHeight
        const transfersHeight = (month.transfers_kobo / maxValue) * plotHeight
        const savingsX = center - barWidth - 1
        const transfersX = center + 1
        return (
          <g key={month.month}>
            {savingsHeight > 0 ? (
              <rect x={savingsX} y={baseline - savingsHeight} width={barWidth} height={Math.max(savingsHeight, 2)} rx="4" fill="#34a7f5" />
            ) : null}
            {transfersHeight > 0 ? (
              <rect x={transfersX} y={baseline - transfersHeight} width={barWidth} height={Math.max(transfersHeight, 2)} rx="4" fill="#111827" />
            ) : null}
            <text x={center} y={baseline + 16} textAnchor="middle" fontSize="8.5" fill="#8a93a1">
              {monthLabel(month.month)}
            </text>
          </g>
        )
      })}
    </svg>
  )
}

export function DashboardPage() {
  const [data, setData] = useState<Dashboard | null>(null)
  const [error, setError] = useState('')
  const [copied, setCopied] = useState(false)
  const [noticeIndex, setNoticeIndex] = useState(0)
  const [activeSlide, setActiveSlide] = useState(0)
  const [range, setRange] = useState<'3' | '6'>('6')
  const carouselRef = useRef<HTMLDivElement>(null)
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
    try {
      await navigator.clipboard.writeText(data.virtual_account.account_number)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1800)
    } catch {
      setCopied(false)
    }
  }

  function onCarouselScroll() {
    const el = carouselRef.current
    if (!el) return
    const card = el.querySelector<HTMLElement>('.home-carousel-card')
    if (!card) return
    const index = Math.round(el.scrollLeft / (card.offsetWidth + 12))
    setActiveSlide(Math.max(0, Math.min(2, index)))
  }

  if (error) {
    return (
      <div className="home-stage">
        <div className="home-frame home-frame-error">
          <Alert tone="danger">{error}</Alert>
          <button type="button" className="p-btn" onClick={() => void refresh()}>
            Try again
          </button>
        </div>
      </div>
    )
  }
  if (!data) {
    return (
      <div className="home-stage">
        <div className="home-frame home-frame-error">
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
  const bankName = data.virtual_account?.bank_name || 'your bank'
  const base = data.partition_base_kobo || data.total_salary_received_kobo || data.salary_balance_kobo
  const savings = data.savings_allocation_kobo || 0
  const transfers = data.transfers_allocation_kobo || 0
  const remainder = base > 0 ? Math.max(base - savings - transfers, 0) : Math.max(data.salary_balance_kobo, 0)
  const percentLeft = base > 0 ? Math.min(100, Math.max(0, Math.round((remainder / base) * 100))) : 0

  const notifications = data.notifications ?? []
  const activeNote = notifications[Math.min(noticeIndex, Math.max(notifications.length - 1, 0))]
  const notificationBody = activeNote?.body ?? 'Your salary, splits and transfers will appear here.'
  const notificationTitle = activeNote?.title ?? 'Notification'

  const flow = data.cashflow ?? []
  const visibleFlow = range === '3' ? flow.slice(-3) : flow
  const hasFlow = visibleFlow.some((month) => month.total_kobo > 0)
  const flowTotal = base || flow.reduce((sum, month) => sum + month.total_kobo, 0)
  const change = data.salary_change_percent || 0
  const changeText = `${change >= 0 ? '+' : ''}${Math.round(change)}% from last month`
  const showChange = data.last_month_salary_kobo > 0 && Math.abs(change) >= 0.5
  const walletCount = data.wallets.length

  return (
    <div className="home-stage">
      <div className="home-frame">
        <div className="home-scroll">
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
                  <BellIcon size={15} /> {notificationTitle}
                </span>
                <Link to="/activity" className="home-view-link">
                  View <ChevronRightIcon size={14} />
                </Link>
              </div>
              <p>{notificationBody}</p>
              <div className="home-dots">
                {Array.from({ length: Math.max(notifications.length, 1) }, (_, index) => (
                  <button
                    key={index}
                    type="button"
                    aria-label={`Notification ${index + 1}`}
                    className={index === Math.min(noticeIndex, Math.max(notifications.length - 1, 0)) ? 'on' : ''}
                    onClick={() => setNoticeIndex(index)}
                  />
                ))}
              </div>
            </div>
          </div>

          <div className="home-sheet">
            {notice ? <Alert tone="success">{notice}</Alert> : null}
            <Link to="/wallets" className="home-create-wallet">
              <span>+</span> Create Wallet
            </Link>

            <div className="home-carousel" ref={carouselRef} onScroll={onCarouselScroll}>
              <section className="home-balance-card home-carousel-card">
                <div className="home-balance-head">
                  <span>Unallocated Balance</span>
                  <Link to="/salary-partitions" className="home-configure-link">
                    Configure <ChevronRightIcon size={15} />
                  </Link>
                </div>
                <div className="home-balance-amount">{koboToNaira(data.salary_balance_kobo)}</div>
                <div className="home-balance-note">Direct deposit via {bankName}</div>
              </section>

              <section className="home-balance-card home-carousel-card">
                <div className="home-balance-head">
                  <span>Total In Wallet</span>
                  <Link to="/wallets" className="home-configure-link">
                    Manage <ChevronRightIcon size={15} />
                  </Link>
                </div>
                <div className="home-balance-amount">{koboToNaira(data.total_wallet_kobo)}</div>
                <div className="home-balance-note">
                  {walletCount === 0 ? 'No wallets yet' : `${walletCount} active wallet${walletCount === 1 ? '' : 's'}`}
                </div>
              </section>

              <section className="home-balance-card home-carousel-card">
                <div className="home-balance-head">
                  <span>Next Split Run</span>
                  <Link to="/salary-partitions" className="home-configure-link">
                    Setup <ChevronRightIcon size={15} />
                  </Link>
                </div>
                <div className="home-balance-amount">{data.next_split_date ? shortDate(data.next_split_date) : 'Set payday'}</div>
                <div className="home-balance-note">
                  {data.next_split_date ? 'Expected on your next payday' : 'Add your payday in Salary Partitions'}
                </div>
              </section>
            </div>

            <div className="home-page-dots">
              {[0, 1, 2].map((index) => (
                <span key={index} className={index === activeSlide ? 'on' : ''} />
              ))}
            </div>

            <div className="home-quick-list">
              <Link to="/salary-partitions" className="home-quick-row">
                <span>Split Allocation</span>
                <ChevronRightIcon size={17} />
              </Link>
              <Link to="/wallets" className="home-quick-row">
                <span>Total In Wallet</span>
                <ChevronRightIcon size={17} />
              </Link>
              <Link to="/rules" className="home-quick-row">
                <span>Next Split Runs</span>
                <ChevronRightIcon size={17} />
              </Link>
            </div>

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
                Your expected payday has passed and no salary has landed this month. Share your salary account with your employer.
              </Alert>
            ) : null}

            <section className="home-partition-card">
              <div className="home-partition-head">
                <h2>Salary Partition</h2>
                <Link to="/rules" className="home-configure-link">
                  See Rules <ChevronRightIcon size={15} />
                </Link>
              </div>
              <div className="home-partition-box">
                <div className="home-donut-row">
                  <PartitionDonut
                    savings={savings}
                    transfers={transfers}
                    total={base}
                    remainder={remainder}
                    percentLeft={percentLeft}
                  />
                  <Link to="/salary-partitions" className="home-donut-plus" aria-label="Configure salary partitions">
                    +
                  </Link>
                </div>
                <div className="home-partition-legend">
                  <Link to="/rules" className="home-legend-item">
                    <span className="home-legend-bar blue" />
                    <span className="home-legend-text">
                      <strong>{koboToNaira(savings)}</strong>
                      <span>Savings Vaults</span>
                    </span>
                    <ChevronRightIcon size={16} />
                  </Link>
                  <Link to="/rules" className="home-legend-item">
                    <span className="home-legend-bar dark" />
                    <span className="home-legend-text">
                      <strong>{koboToNaira(transfers)}</strong>
                      <span>Transfers &amp; Bills</span>
                    </span>
                    <ChevronRightIcon size={16} />
                  </Link>
                </div>
              </div>
            </section>

            <section className="home-partition-card home-flow-card">
              <h2>Salary Allocation &amp; Split Cash Flow</h2>
              <div className="home-flow-total">
                <strong>{koboToNaira(flowTotal)}</strong>
                {showChange ? (
                  <span className={`home-flow-change ${change < 0 ? 'down' : ''}`}>{changeText}</span>
                ) : null}
              </div>
              <div className="home-flow-legend">
                <span>
                  <i className="blue" /> Savings Vaults
                </span>
                <span>
                  <i className="dark" /> Transfers &amp; Bills
                </span>
              </div>

              {hasFlow ? (
                <>
                  <div className="home-flow-range">
                    <select value={range} onChange={(e) => setRange(e.target.value as '3' | '6')} aria-label="Cash flow range">
                      <option value="6">Last 6 months</option>
                      <option value="3">Last 3 months</option>
                    </select>
                  </div>
                  <CashflowChart months={visibleFlow} />
                </>
              ) : (
                <div className="home-flow-empty">
                  <svg viewBox="0 0 160 76" aria-hidden="true">
                    <rect x="52" y="8" width="56" height="12" rx="4" fill="#f1f3f6" />
                    <circle cx="60" cy="14" r="2.4" fill="#9aa3af" />
                    <rect x="40" y="30" width="80" height="18" rx="4" fill="#e9edf2" />
                    <circle cx="52" cy="39" r="3" fill="#4b5563" />
                    <rect x="60" y="36" width="42" height="2.6" rx="1.3" fill="#4b5563" />
                    <rect x="60" y="41" width="26" height="2.6" rx="1.3" fill="#c3cad4" />
                    <rect x="56" y="56" width="48" height="12" rx="4" fill="#f1f3f6" />
                    <circle cx="64" cy="62" r="2.4" fill="#9aa3af" />
                  </svg>
                  <p>No Information Yet</p>
                </div>
              )}
            </section>

            <section className="home-section-card">
              <div className="home-section-head">
                <h2>Salary account</h2>
                {data.virtual_account ? (
                  <span className={`home-account-status ${data.virtual_account.status === 'active' ? 'on' : ''}`}>
                    {data.virtual_account.status === 'active' ? 'Active' : data.virtual_account.status}
                  </span>
                ) : null}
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
          </div>
        </div>

        <nav className="home-bottom-nav" aria-label="Main navigation">
          <div className="home-nav-pill">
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
          </div>
          <Link to="/salary-partitions" className="home-fab" aria-label="Configure salary partitions">
            +
          </Link>
        </nav>
      </div>
    </div>
  )
}
