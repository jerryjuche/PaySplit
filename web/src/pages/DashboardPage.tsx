import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Link, useLocation } from 'react-router-dom'
import { api } from '../api'
import { CompleteSetupModal } from '../components/CompleteSetupModal'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type { CashflowMonth, Dashboard, SplitRunSummary, Transaction, Wallet } from '../types'
import { koboToNaira, titleCase } from '../ui'
import {
  FilterTabs,
  LongDate,
  SearchBox,
  WalletGlyph,
  dateTimeRows,
  greetingFor,
  txStatusLabel,
  walletTone,
} from '../components/adminUi'
import {
  IconBell,
  IconChevronRight,
  IconDownload,
  IconEye,
  IconTrend,
} from '../components/AdminIcons'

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

function initials(name?: string, email?: string) {
  const source = (name || email || '?').trim()
  const parts = source.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase()
  return source.slice(0, 2).toUpperCase()
}

function fullDate(value: Date) {
  const weekday = value.toLocaleDateString('en-US', { weekday: 'long' })
  const month = value.toLocaleDateString('en-US', { month: 'long' })
  const day = value.getDate()
  const year = value.getFullYear()
  const suffix =
    day > 3 && day < 21
      ? 'th'
      : day % 10 === 1
        ? 'st'
        : day % 10 === 2
          ? 'nd'
          : day % 10 === 3
            ? 'rd'
            : 'th'
  return `${weekday}, ${month} ${day}${suffix}, ${year}`
}

function monthLabel(month: string) {
  const date = new Date(`${month}-01T00:00:00`)
  if (Number.isNaN(date.getTime())) return month
  return date.toLocaleDateString('en-US', { month: 'short', year: '2-digit' })
}

function longDate(value?: string) {
  if (!value) return ''
  const date = new Date(value.length === 10 ? `${value}T00:00:00` : value)
  if (Number.isNaN(date.getTime())) return value
  return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
}

function triggerDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function compactNaira(kobo: number) {
  const naira = kobo / 100
  if (naira >= 1_000_000) return `₦${(naira / 1_000_000).toFixed(1)}m`
  if (naira >= 1_000) return `₦${Math.round(naira / 1_000)}k`
  return `₦${Math.round(naira)}`
}

function CashflowBars({ months }: { months: CashflowMonth[] }) {
  const width = 620
  const height = 250
  const left = 56
  const right = 16
  const top = 20
  const mid = 125
  const halfHeight = mid - top
  const baseline = mid
  const plotWidth = width - left - right
  const maxValue = Math.max(...months.map((m) => Math.max(m.savings_kobo, m.transfers_kobo)), 1)
  const slot = plotWidth / Math.max(months.length, 1)
  const barWidth = Math.min(18, slot / 3.4)

  function signedCompact(kobo: number) {
    const sign = kobo < 0 ? '-' : ''
    return `${sign}${compactNaira(Math.abs(kobo))}`
  }

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="c-flow-svg" role="img" aria-label="Salary allocation and split cash flow chart">
      {[-3, -2, -1, 0, 1, 2, 3].map((step) => {
        const part = step / 3
        const y = baseline - halfHeight * part
        return (
          <g key={step}>
            <line
              x1={left}
              y1={y}
              x2={width - right}
              y2={y}
              stroke={step === 0 ? '#b9c2cf' : '#eef1f5'}
              strokeDasharray={step === 0 ? '5 5' : undefined}
              strokeWidth="1"
            />
            <text x={left - 10} y={y + 4} textAnchor="end" fontSize="11" fill="#98a2b3">
              {signedCompact(maxValue * part)}
            </text>
          </g>
        )
      })}
      {months.map((month, index) => {
        const center = left + slot * index + slot / 2
        const savingsHeight = (month.savings_kobo / maxValue) * halfHeight
        const transfersHeight = (month.transfers_kobo / maxValue) * halfHeight
        return (
          <g key={month.month}>
            {savingsHeight > 0 ? (
              <rect
                x={center - barWidth - 2}
                y={baseline - savingsHeight}
                width={barWidth}
                height={Math.max(savingsHeight, 3)}
                rx="5"
                fill="#22a6f2"
              />
            ) : null}
            {transfersHeight > 0 ? (
              <rect
                x={center + 2}
                y={baseline}
                width={barWidth}
                height={Math.max(transfersHeight, 3)}
                rx="5"
                fill="#0d1726"
              />
            ) : null}
            <text x={center} y={baseline + halfHeight + 18} textAnchor="middle" fontSize="11" fill="#98a2b3">
              {monthLabel(month.month)}
            </text>
          </g>
        )
      })}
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
  const radius = 74
  const circumference = 2 * Math.PI * radius
  const savingsLen = total > 0 ? Math.min(1, savings / total) * circumference : 0
  const transfersLen = total > 0 ? Math.min(1, transfers / total) * circumference : 0
  const gap = total > 0 ? 10 : 0
  return (
    <div className="c-donut">
      <svg viewBox="0 0 200 200" className="c-donut-svg" aria-hidden="true">
        <circle cx="100" cy="100" r="58" fill="none" stroke="#dbe2ec" strokeWidth="2" strokeDasharray="4 6" />
        {savingsLen > gap ? (
          <circle
            cx="100"
            cy="100"
            r={radius}
            fill="none"
            stroke="#22a6f2"
            strokeWidth="14"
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
            stroke="#0d1726"
            strokeWidth="14"
            strokeLinecap="round"
            strokeDasharray={`${transfersLen - gap} ${circumference}`}
            strokeDashoffset={-(savingsLen + gap)}
            transform="rotate(-90 100 100)"
          />
        ) : null}
      </svg>
      <div className="c-donut-inner">
        <span>Spend Account Remainder</span>
        <strong>{koboToNaira(remainder)}</strong>
        <em>{percentLeft}% Left for Living</em>
      </div>
    </div>
  )
}

type ActivityRow = {
  id: string
  name: string
  category: string
  date: string
  status: string
  amountKobo: number
  income: boolean
  group: 'vault' | 'transfer' | 'other'
}

function buildActivityRows(data: Dashboard): ActivityRow[] {
  const walletMap = new Map<string, Wallet>(data.wallets.map((w) => [w.id, w]))
  const rows: ActivityRow[] = (data.recent_transactions ?? []).map((tx: Transaction) => {
    const wallet = tx.wallet_id ? walletMap.get(tx.wallet_id) : undefined
    const income = tx.type === 'salary' || tx.type === 'wallet_to_salary'
    let name = tx.memo || titleCase(tx.type)
    let category = titleCase(tx.type)
    let group: ActivityRow['group'] = 'other'
    if (tx.type === 'salary') {
      name = 'Primary Spend Account'
      category = 'Payroll Salary'
      group = 'other'
    } else if (wallet) {
      name = `${wallet.name} ${income ? 'Wallet' : 'Wallet'}`
      category = titleCase(wallet.category)
      group = 'vault'
    } else if (tx.type === 'transfer' || tx.type === 'bills' || tx.beneficiary_id) {
      name = tx.memo || 'Transfer to Beneficiary'
      category = 'Transfer'
      group = 'transfer'
    } else if (tx.type === 'split' || tx.type === 'save') {
      group = 'vault'
    }
    return {
      id: tx.id,
      name,
      category,
      date: tx.created_at,
      status: txStatusLabel(tx.status).tone,
      amountKobo: tx.amount_kobo,
      income,
      group,
    }
  })
  const runRows: ActivityRow[] = (data.recent_runs ?? [])
    .filter((run: SplitRunSummary) => run.status !== 'completed')
    .map((run) => ({
      id: `run-${run.id}`,
      name: 'Salary split run',
      category: 'Split',
      date: run.created_at,
      status: txStatusLabel(run.status).tone,
      amountKobo: run.total_kobo,
      income: true,
      group: 'other',
    }))
  return [...rows, ...runRows].sort((a, b) => new Date(b.date).getTime() - new Date(a.date).getTime())
}

export function DashboardPage() {
  const navigate = useNavigate()
  const { user } = useAuth()
  const [data, setData] = useState<Dashboard | null>(null)
  const [error, setError] = useState('')
  const [exporting, setExporting] = useState(false)
  const [noticeIndex, setNoticeIndex] = useState(0)
  const [range, setRange] = useState<'3' | '6'>('6')
  const [setupOpen, setSetupOpen] = useState(false)
  const [activitySearch, setActivitySearch] = useState('')
  const [activityFilter, setActivityFilter] = useState('all')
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

  async function exportStatement() {
    setExporting(true)
    try {
      const blob = await api.exportStatement('csv')
      triggerDownload(blob, 'paysplit-statement.csv')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not export your statement.')
    } finally {
      setExporting(false)
    }
  }

  const rows = useMemo(() => (data ? buildActivityRows(data) : []), [data])
  const filteredRows = useMemo(() => {
    const q = activitySearch.trim().toLowerCase()
    return rows.filter((row) => {
      if (activityFilter === 'vault' && row.group !== 'vault') return false
      if (activityFilter === 'transfer' && row.group !== 'transfer') return false
      if (!q) return true
      return [row.name, row.category].join(' ').toLowerCase().includes(q)
    })
  }, [rows, activitySearch, activityFilter])

  if (error && !data) {
    return (
      <div className="c-dash">
        <div className="c-dash-body">
          <div className="adm-alert danger">{error}</div>
          <button type="button" className="adm-btn primary" onClick={() => void refresh()}>
            Try again
          </button>
        </div>
      </div>
    )
  }

  if (!data) {
    return (
      <div className="adm-loading">
        <span className="adm-spinner" /> Loading your overview…
      </div>
    )
  }

  const step = nextSteps[data.next_step]
  const accountName = data.virtual_account?.account_name || user?.full_name || ''
  const firstName = user?.first_name || accountName.split(' ')[0] || 'there'
  const bankName = data.virtual_account?.bank_name || 'your bank'
  const base = data.partition_base_kobo || data.total_salary_received_kobo || data.salary_balance_kobo
  const savings = data.savings_allocation_kobo || 0
  const transfers = data.transfers_allocation_kobo || 0
  const remainder = base > 0 ? Math.max(base - savings - transfers, 0) : Math.max(data.salary_balance_kobo, 0)
  const percentLeft = base > 0 ? Math.min(100, Math.max(0, Math.round((remainder / base) * 100))) : 0
  const notifications = data.notifications ?? []
  const activeNote = notifications[Math.min(noticeIndex, Math.max(notifications.length - 1, 0))]
  const flow = data.cashflow ?? []
  const visibleFlow = range === '3' ? flow.slice(-3) : flow
  const hasFlow = visibleFlow.some((month) => month.total_kobo > 0)
  const flowTotal = base || flow.reduce((sum, month) => sum + month.total_kobo, 0)
  const change = data.salary_change_percent || 0
  const showChange = data.last_month_salary_kobo > 0 && Math.abs(change) >= 0.5
  const nextSplit = longDate(data.next_split_date)
  const fundLabel = nextSplit ? (data.salary_awaited ? 'Awaited' : 'Scheduled') : 'Unavailable'
  const fundTone = nextSplit ? (data.salary_awaited ? 'warning' : 'success') : 'danger'

  return (
    <>
      <div className="c-dash-mobile">
        <header className="cm-topbar">
          <div className="cm-user">
            <Link to="/profile" className="cm-avatar" aria-label="Profile and settings">
              {initials(user?.full_name, user?.email)}
            </Link>
            <div>
              <div className="cm-greeting">Hi, {firstName}!</div>
              <div className="cm-greeting-date">{fullDate(new Date())}</div>
            </div>
          </div>
          <Link to="/notifications" className="cm-bell" aria-label="Notifications">
            <IconBell size={18} />
          </Link>
        </header>

        <section className="cm-card cm-balance">
          <div className="cm-balance-top">
            <div className="cm-balance-label">Unallocated Balance</div>
            <Link to="/salary-partitions" className="cm-link cm-link-underline">
              Configure <IconChevronRight size={14} />
            </Link>
          </div>
          <strong className="cm-balance-amount">{koboToNaira(data.salary_balance_kobo || base)}</strong>
          <div className="cm-balance-foot">
            <span>Direct deposit via {bankName}</span>
          </div>
        </section>

        <div className="cm-action-rows">
          <Link to="/rules" className="cm-action-row">
            <span>Split Allocation</span>
            <IconChevronRight size={16} />
          </Link>
          <Link to="/wallets" className="cm-action-row">
            <span>Total In Wallet</span>
            <IconChevronRight size={16} />
          </Link>
          <Link to="/activity" className="cm-action-row">
            <span>Next Split Runs</span>
            <IconChevronRight size={16} />
          </Link>
        </div>

        <section className="cm-card cm-partition">
          <div className="cm-card-row">
            <strong>Salary Partition</strong>
            <Link to="/rules" className="cm-link">
              See Rules <IconChevronRight size={14} />
            </Link>
          </div>
          <div className="cm-donut-wrap">
            <PartitionDonut
              savings={savings}
              transfers={transfers}
              total={base}
              remainder={remainder}
              percentLeft={percentLeft}
            />
            <Link to="/salary-partitions" className="cm-plus" aria-label="Configure salary partitions">+</Link>
          </div>
          <div className="cm-partition-legend">
            <Link to="/wallets" className="cm-legend-item">
              <span className="cm-pill blue" />
              <span>
                <strong>{koboToNaira(savings)}</strong>
                <em>Savings Vaults</em>
              </span>
              <IconChevronRight size={15} />
            </Link>
            <div className="cm-divider" />
            <Link to="/rules" className="cm-legend-item">
              <span className="cm-pill dark" />
              <span>
                <strong>{koboToNaira(transfers)}</strong>
                <em>Transfers &amp; Bills</em>
              </span>
              <IconChevronRight size={15} />
            </Link>
          </div>
        </section>

        <section className="cm-card cm-cashflow">
          <h2>Salary Allocation &amp; Split Cash Flow</h2>
          <div className="cm-cashflow-head">
            <strong>{koboToNaira(flowTotal)}</strong>
            {showChange ? <span className="cm-badge">+{Math.round(change)}%</span> : null}
            {showChange ? <span className="cm-cashflow-from">from last month</span> : null}
          </div>
          <div className="cm-legend-row">
            <span>
              <i className="blue" /> Savings Vaults
            </span>
            <span>
              <i className="dark" /> Transfers &amp; Bills
            </span>
          </div>
          <button type="button" className="cm-date-filter">
            Dec 01 - Dec 09 <span>▾</span>
          </button>
          {hasFlow ? (
            <CashflowBars months={visibleFlow} />
          ) : (
            <div className="c-flow-empty">
              <p>No Information Yet</p>
            </div>
          )}
        </section>
      </div>

      <div className="c-dash-desktop">
        <div className="c-dash">
          <section className="c-hero">
        <div className="c-hero-inner">
          <div className="c-notif-strip">
            <button
              type="button"
              className="c-notif-pill"
              onClick={() => setNoticeIndex((i) => (notifications.length ? (i + 1) % notifications.length : 0))}
              title="Next notification"
            >
              <span className="c-notif-dot" />
              <strong>{activeNote?.title || 'Notification'}</strong>
              <span className="c-notif-body">{activeNote?.body || 'Your salary, splits and transfers will appear here.'}</span>
              <Link to="/activity" className="c-notif-view" onClick={(e) => e.stopPropagation()}>
                View <IconChevronRight size={13} />
              </Link>
            </button>
            <div className="c-hero-dots">
              {Array.from({ length: Math.max(notifications.length, 1) }, (_, i) => (
                <button
                  key={i}
                  type="button"
                  aria-label={`Notification ${i + 1}`}
                  className={i === Math.min(noticeIndex, Math.max(notifications.length - 1, 0)) ? 'on' : ''}
                  onClick={() => setNoticeIndex(i)}
                />
              ))}
            </div>
          </div>

          <div className="c-hero-row">
            <div>
              <h1>
                {greetingFor(new Date())}, {firstName}!
              </h1>
              <p>{LongDate(new Date())}</p>
              {data ? (
                <div className="c-hero-revenue">
                  <span className="c-hero-revenue-label">Total Revenue</span>
                  <strong className="c-hero-revenue-value">{koboToNaira(data.total_salary_received_kobo)}</strong>
                  <span className="c-hero-revenue-meta">
                    Direct deposit via {data.virtual_account?.bank_name || 'your bank'}{' '}
                    <Link to="/profile" className="c-hero-revenue-link">
                      Configure
                    </Link>
                  </span>
                </div>
              ) : null}
            </div>
            <div className="c-hero-actions">
              <button type="button" className="c-export-btn" onClick={() => void exportStatement()} disabled={exporting}>
                {exporting ? 'Exporting…' : 'Export'} <IconDownload size={16} />
              </button>
              <Link to="/wallets?create=1" className="adm-btn primary">
                + Create Wallet
              </Link>
            </div>
          </div>
        </div>
      </section>

      <div className="c-dash-body">
        {notice ? <div className="adm-alert success">{notice}</div> : null}
        {error ? <div className="adm-alert danger">{error}</div> : null}
        {step ? (
          <div className="c-next-step">
            <div>
              <span className="c-eyebrow">Next step</span>
              <strong>{step.title}</strong>
              <p>{step.body}</p>
            </div>
            <Link to={step.to} className="adm-btn primary sm">
              {step.cta}
            </Link>
          </div>
        ) : null}
        {data.salary_awaited ? (
          <div className="adm-alert warning">
            Your expected payday has passed and no salary has landed this month. Share your salary account with your employer.
          </div>
        ) : null}

        <div className="c-stat-grid">
          <div className="c-stat-card">
            <div className="c-stat-head">
              <span>Total Revenue</span>
              <IconChevronRight size={16} />
            </div>
            <strong className="c-stat-value">{koboToNaira(base)}</strong>
            <div className="c-stat-note">
              <span>Direct deposit via {bankName}</span>
              <Link to="/salary-partitions">Configure</Link>
            </div>
          </div>
          <div className="c-stat-card">
            <div className="c-stat-head">
              <span>Total In Wallets</span>
              <IconChevronRight size={16} />
            </div>
            <strong className="c-stat-value">{koboToNaira(data.total_wallet_kobo)}</strong>
            <div className="c-stat-note">
              <span>
                {data.wallets.length} wallet{data.wallets.length === 1 ? '' : 's'}
              </span>
              <Link to="/wallets">View wallets</Link>
            </div>
          </div>
          <div className="c-stat-card">
            <div className="c-stat-head">
              <span>Salary Remaining</span>
              <IconChevronRight size={16} />
            </div>
            <strong className="c-stat-value">{koboToNaira(data.salary_balance_kobo)}</strong>
            <div className="c-stat-note">
              <span>Unallocated salary balance</span>
              <Link to="/rules">See rules</Link>
            </div>
          </div>
          <div className="c-stat-card">
            <div className="c-stat-head">
              <span>Next Split Run</span>
              <IconChevronRight size={16} />
            </div>
            <strong className="c-stat-value small">{nextSplit || 'Set payday'}</strong>
            <div className="c-stat-note">
              <span>Fund Status</span>
              <em className={`c-fund ${fundTone}`}>{fundLabel}</em>
            </div>
          </div>
        </div>

        <div className="c-dash-two">
          <section className="c-card">
            <div className="c-card-head">
              <h2>Salary Allocation &amp; Split Cash Flow</h2>
            </div>
            <div className="c-flow-total">
              <strong>{koboToNaira(flowTotal)}</strong>
              {showChange ? (
                <span className={`c-flow-change ${change < 0 ? 'down' : ''}`}>
                  <IconTrend size={13} /> {change >= 0 ? '+' : ''}
                  {Math.round(change)}% from last month
                </span>
              ) : null}
            </div>
            <div className="c-flow-meta">
              <div className="c-flow-legend">
                <span>
                  <i className="blue" /> Wallets &amp; Vaults
                </span>
                <span>
                  <i className="dark" /> Transfers &amp; Bills
                </span>
              </div>
              <FilterTabs
                tabs={[
                  { key: '3', label: '3 months' },
                  { key: '6', label: '6 months' },
                ]}
                value={range}
                onChange={(key) => setRange(key as '3' | '6')}
              />
            </div>
            {hasFlow ? (
              <CashflowBars months={visibleFlow} />
            ) : (
              <div className="c-flow-empty">
                <p>No Information Yet</p>
                <span>Your salary allocation history will show here after your first split.</span>
              </div>
            )}
          </section>

          <section className="c-card c-partition-card">
            <div className="c-card-head">
              <h2>Salary Partition</h2>
              <Link to="/rules" className="c-head-link">
                Edit rule <IconChevronRight size={14} />
              </Link>
            </div>
            <PartitionDonut
              savings={savings}
              transfers={transfers}
              total={base}
              remainder={remainder}
              percentLeft={percentLeft}
            />
            <div className="c-partition-legend">
              <Link to="/wallets" className="c-legend-item">
                <span className="c-legend-bar blue" />
                <span>
                  <em>Wallets &amp; Vaults</em>
                  <strong>{koboToNaira(savings)}</strong>
                </span>
                <IconChevronRight size={15} />
              </Link>
              <Link to="/rules" className="c-legend-item">
                <span className="c-legend-bar dark" />
                <span>
                  <em>Transfers &amp; Bills</em>
                  <strong>{koboToNaira(transfers)}</strong>
                </span>
                <IconChevronRight size={15} />
              </Link>
            </div>
          </section>
        </div>

        <div className="c-dash-two c-dash-bottom">
          <section className="c-card">
            <div className="c-card-head">
              <h2>Recent Activity &amp; Splits</h2>
              <div className="c-card-tools">
                <SearchBox value={activitySearch} onChange={setActivitySearch} placeholder="Search" />
                <FilterTabs
                  tabs={[
                    { key: 'all', label: 'All' },
                    { key: 'vault', label: 'Vaults' },
                    { key: 'transfer', label: 'Transfer' },
                  ]}
                  value={activityFilter}
                  onChange={setActivityFilter}
                />
              </div>
            </div>
            {filteredRows.length === 0 ? (
              <div className="adm-empty">No activity yet.</div>
            ) : (
              <div className="c-table-wrap">
                <table className="c-table">
                  <thead>
                    <tr>
                      <th>Destination / Rule</th>
                      <th>Category</th>
                      <th>Date</th>
                      <th>Status</th>
                      <th className="right">Amount</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {filteredRows.slice(0, 5).map((row) => (
                      <tr key={row.id}>
                        <td>
                          <span className="c-dest-icon">
                            <IconEye size={12} />
                          </span>
                          {row.name}
                        </td>
                        <td>
                          <span className="adm-cat-pill">{row.category}</span>
                        </td>
                        <td>{dateTimeRows(row.date).split(' | ')[0]}</td>
                        <td>
                          <span className={`adm-pill ${row.status}`}>
                            {row.status === 'success' ? 'Success' : row.status === 'warning' ? 'Pending' : 'Failed'}
                          </span>
                        </td>
                        <td className={`right c-amount ${row.income ? 'in' : 'out'}`}>
                          {row.income ? '' : '-'}
                          {koboToNaira(row.amountKobo)}
                        </td>
                        <td className="right">
                          <Link to="/activity" className="adm-eye" aria-label="View transaction">
                            <IconChevronRight size={16} />
                          </Link>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            <div className="c-card-foot">
              <span>
                Showing {Math.min(filteredRows.length, 5)} of {filteredRows.length} activity entries
              </span>
              <Link to="/activity" className="adm-foot-link">
                View Full Ledger <IconChevronRight size={14} />
              </Link>
            </div>
          </section>

          <section className="c-card">
            <div className="c-card-head">
              <h2>Wallets</h2>
              <Link to="/wallets" className="adm-eye" aria-label="View all wallets">
                <IconChevronRight size={17} />
              </Link>
            </div>
            {data.wallets.length === 0 ? (
              <div className="adm-empty">
                No wallets yet.{' '}
                <Link to="/wallets?create=1" className="c-head-link">
                  Create one
                </Link>
              </div>
            ) : (
              <div className="c-wallet-list">
                {data.wallets.slice(0, 3).map((wallet) => {
                  const tone = walletTone(wallet.category)
                  return (
                    <Link key={wallet.id} to="/wallets" className={`c-wallet-row tone-${tone}`}>
                      <span className={`adm-wallet-tile tone-${tone}`}>
                        <WalletGlyph category={wallet.category} />
                      </span>
                      <span className="c-wallet-text">
                        <strong>{wallet.name}</strong>
                        <em>{titleCase(wallet.category)}</em>
                      </span>
                      <strong className="c-wallet-amount">{koboToNaira(wallet.balance_kobo)}</strong>
                    </Link>
                  )
                })}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
    </div>
      {setupOpen && step ? (
        <CompleteSetupModal
          progress={50}
          onClose={() => setSetupOpen(false)}
          onContinue={() => {
            setSetupOpen(false)
            navigate(step.to)
          }}
        />
      ) : null}
  </>
  )
}
