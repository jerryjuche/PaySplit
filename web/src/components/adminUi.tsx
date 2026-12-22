import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { ApiError, api } from '../api'
import type { AdminUserListItem, PayinIntent, Transaction } from '../types'
import { koboToNaira, nairaToKobo } from '../ui'
import {
  IconCheck,
  IconChevronLeft,
  IconChevronRight,
  IconClose,
  IconSearch,
  IconUsers,
  IconWallet,
  IconShield,
  IconClock,
  IconTrend,
  IconPlane,
  IconPulse,
  IconBriefcase,
  IconTransfer,
} from './AdminIcons'

export type StatTone = 'blue' | 'green' | 'amber' | 'violet'

export function AdminStatCard({
  label,
  value,
  note,
  to,
  icon,
  tone = 'blue',
  linkLabel,
}: {
  label: string
  value: string | number
  note?: string
  to?: string
  icon?: 'users' | 'wallet' | 'shield' | 'clock' | 'trend'
  tone?: StatTone
  linkLabel?: string
}) {
  const iconEl =
    icon === 'users' ? <IconUsers size={18} /> :
    icon === 'wallet' ? <IconWallet size={18} /> :
    icon === 'shield' ? <IconShield size={18} /> :
    icon === 'clock' ? <IconClock size={18} /> :
    icon === 'trend' ? <IconTrend size={18} /> : null
  const body = (
    <>
      <div className="adm-stat-top">
        <span className="adm-stat-label">{label}</span>
        <span className="adm-stat-chev">
          {iconEl ?? <IconChevronRight size={16} />}
        </span>
      </div>
      <div className="adm-stat-value">{value}</div>
      {note || linkLabel ? (
        <div className="adm-stat-note">
          {note ? <span>{note}</span> : <span />}
          {linkLabel ? <em>{linkLabel}</em> : null}
        </div>
      ) : null}
    </>
  )
  if (to) {
    return (
      <Link to={to} className={`adm-stat-card tone-${tone}`}>
        {body}
      </Link>
    )
  }
  return <div className={`adm-stat-card tone-${tone}`}>{body}</div>
}

export function Pill({ tone = 'neutral', children }: { tone?: string; children: React.ReactNode }) {
  return <span className={`adm-pill ${tone}`}>{children}</span>
}

export function AdminAvatar({ name, email, size = 'md' }: { name?: string; email?: string; size?: 'sm' | 'md' | 'lg' }) {
  const source = (name || email || '?').trim()
  const parts = source.split(/\s+/).filter(Boolean)
  const initials = parts.length >= 2 ? (parts[0][0] + parts[1][0]).toUpperCase() : source.slice(0, 2).toUpperCase()
  return <span className={`adm-avatar ${size}`}>{initials}</span>
}

export function ordinal(n: number): string {
  const s = ['th', 'st', 'nd', 'rd']
  const v = n % 100
  return `${n}${s[(v - 20) % 10] || s[v] || s[0]}`
}

export function LongDate(date: Date): string {
  const weekday = date.toLocaleDateString('en-US', { weekday: 'long' })
  const month = date.toLocaleDateString('en-US', { month: 'long' })
  return `${weekday}, ${month} ${ordinal(date.getDate())}, ${date.getFullYear()}`
}

export function greetingFor(date: Date): string {
  const h = date.getHours()
  if (h < 12) return 'Good Morning'
  if (h < 17) return 'Good Afternoon'
  return 'Good Evening'
}

export function shortDate(value?: string): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  return `${d.toLocaleDateString('en-US', { month: 'short' })} ${ordinal(d.getDate())}`
}

export function dateTimeRows(value?: string): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const day = d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
  const time = d.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' }).replace(' ', '')
  return `${day} | ${time}`
}

export function dayOfMonth(value?: string): string {
  if (!value) return '—'
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return '—'
  const day = d.getDate()
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']
  return `${months[d.getMonth()]} ${day}${day % 10 === 1 && day !== 11 ? 'st' : day % 10 === 2 && day !== 12 ? 'nd' : day % 10 === 3 && day !== 13 ? 'rd' : 'th'}`
}

export function maskNumber(value?: string): string {
  if (!value) return '—'
  if (value.includes('*')) return value
  if (value.length <= 4) return value
  return '•'.repeat(Math.min(6, value.length - 4)) + value.slice(-4)
}

export function shortId(value?: string, max = 12): string {
  if (!value) return '—'
  const trimmed = value.trim()
  if (trimmed.length <= max) return trimmed
  if (max <= 4) return trimmed.slice(0, max)
  return `${trimmed.slice(0, Math.max(4, max - 1))}…`
}

export function initialsOf(name?: string, email?: string): string {
  const source = (name || email || '?').trim()
  const parts = source.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase()
  return source.slice(0, 2).toUpperCase()
}

export function AdminBreadcrumb({ items }: { items: { label: string; to?: string }[] }) {
  return (
    <nav className="adm-breadcrumb" aria-label="Breadcrumb">
      {items.map((item, i) => (
        <span key={`${item.label}-${i}`} className="adm-breadcrumb-item">
          {i > 0 ? <span className="adm-breadcrumb-sep">/</span> : null}
          {item.to ? <Link to={item.to}>{item.label}</Link> : <span className="current">{item.label}</span>}
        </span>
      ))}
    </nav>
  )
}

export function Pagination({
  page,
  pageCount,
  onChange,
}: {
  page: number
  pageCount: number
  onChange: (page: number) => void
}) {
  if (pageCount <= 1) return null
  const pages: (number | '...')[] = []
  for (let i = 1; i <= pageCount; i++) {
    if (i === 1 || i === pageCount || Math.abs(i - page) <= 1) pages.push(i)
    else if (pages[pages.length - 1] !== '...') pages.push('...')
  }
  return (
    <div className="adm-pagination">
      <button type="button" className="adm-page-btn" disabled={page <= 1} onClick={() => onChange(page - 1)} aria-label="Previous page">
        <IconChevronLeft size={15} />
      </button>
      {pages.map((p, i) =>
        p === '...' ? (
          <span key={`gap-${i}`} className="adm-page-gap">…</span>
        ) : (
          <button
            key={p}
            type="button"
            className={`adm-page-btn num ${p === page ? 'active' : ''}`}
            onClick={() => onChange(p)}
          >
            {p}
          </button>
        ),
      )}
      <button type="button" className="adm-page-btn" disabled={page >= pageCount} onClick={() => onChange(page + 1)} aria-label="Next page">
        <IconChevronRight size={15} />
      </button>
    </div>
  )
}

export function SearchBox({
  value,
  onChange,
  placeholder = 'Search',
  onSubmit,
}: {
  value: string
  onChange: (value: string) => void
  placeholder?: string
  onSubmit?: (event: React.FormEvent) => void
}) {
  const inner = (
    <div className="adm-search-box">
      <IconSearch size={15} />
      <input value={value} onChange={(e) => onChange(e.target.value)} placeholder={placeholder} aria-label={placeholder} />
    </div>
  )
  if (onSubmit) {
    return (
      <form onSubmit={onSubmit} className="adm-search-box-form">
        {inner}
      </form>
    )
  }
  return inner
}

export function FilterTabs({
  tabs,
  value,
  onChange,
}: {
  tabs: { key: string; label: string }[]
  value: string
  onChange: (key: string) => void
}) {
  return (
    <div className="adm-filter-tabs" role="tablist">
      {tabs.map((tab) => (
        <button
          key={tab.key}
          type="button"
          role="tab"
          aria-selected={value === tab.key}
          className={value === tab.key ? 'active' : ''}
          onClick={() => onChange(tab.key)}
        >
          {tab.label}
        </button>
      ))}
    </div>
  )
}

export function isPaidThisMonth(value?: string): boolean {
  if (!value) return false
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return false
  const now = new Date()
  return d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth()
}

export function ineligibleLabel(reason?: string): string {
  switch (reason) {
    case 'email_not_verified':
      return 'Email not verified'
    case 'kyc_not_verified':
      return 'KYC not approved'
    case 'va_not_active':
      return 'No active salary account'
    default:
      return reason ? reason.replace(/_/g, ' ') : 'not eligible for a pay-in'
  }
}

export function PaySalaryModal({
  user,
  onClose,
  onDone,
}: {
  user: AdminUserListItem
  onClose: () => void
  onDone: (message: string) => void
}) {
  const eligible = user.payin_eligible
  const suggested = user.user.monthly_salary_kobo ? String(user.user.monthly_salary_kobo / 100) : ''
  const [amount, setAmount] = useState(suggested)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [created, setCreated] = useState<{ id: string; reference?: string; amount_kobo: number; checkoutUrl: string } | null>(null)
  const [pending, setPending] = useState<PayinIntent[]>([])
  const [sandbox, setSandbox] = useState(false)

  useEffect(() => {
    api.systemStatus().then((s) => setSandbox(Boolean(s.sandbox_tools_enabled))).catch(() => undefined)
    api.adminPayins()
      .then((res) => {
        setPending(
          res.payins.filter(
            (p) => p.user_id === user.user.id && p.status !== 'paid' && p.status !== 'failed',
          ),
        )
      })
      .catch(() => undefined)
  }, [user.user.id])

  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key === 'Escape' && !busy) onClose()
    }
    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [busy, onClose])

  async function creditPayin(id: string, doneMessage: string) {
    setError('')
    setBusy(id)
    try {
      await api.adminSimulatePayin(id)
      setCreated(null)
      setPending((list) => list.filter((p) => p.id !== id))
      onDone(doneMessage)
      onClose()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'sandbox_disabled') {
        setSandbox(false)
        setError('Sandbox tools are off on this API, so the salary cannot be credited here.')
      } else {
        setError(err instanceof Error ? err.message : 'Could not credit the pay-in.')
      }
    } finally {
      setBusy('')
    }
  }

  async function simulate(id: string) {
    if (!window.confirm('Credit this salary now? The money is added to the customer account.')) return
    await creditPayin(id, 'Salary seeded. The customer account is credited.')
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    const kobo = nairaToKobo(amount)
    if (kobo <= 0) {
      setError('Enter an amount greater than zero.')
      return
    }
    if (sandbox) {
      const label = koboToNaira(kobo)
      const who = user.user.full_name || user.user.email || 'this customer'
      if (!window.confirm(`Seed ${label} into ${who}'s salary account now?`)) return
    }
    setError('')
    setBusy('create')
    try {
      const res = await api.adminCreatePayin(user.user.id, kobo, crypto.randomUUID())
      const next = {
        id: res.payin.id,
        reference: res.payin.reference,
        amount_kobo: res.payin.amount_kobo,
        checkoutUrl: res.checkout_url || res.payin.checkout_url || '',
      }
      setCreated(next)
      setPending((list) => [res.payin, ...list.filter((p) => p.id !== res.payin.id)])
      if (sandbox) {
        setBusy(res.payin.id)
        await creditPayin(res.payin.id, 'Salary seeded. The customer account is credited.')
        return
      }
      onDone('Pay-in created. Open the checkout link to finish the payment.')
    } catch (err) {
      if (err instanceof ApiError && err.code === 'provider_unconfigured') {
        setError('Paystack is not configured on the API, so no pay-in was created.')
      } else {
        setError(err instanceof Error ? err.message : 'Could not create the pay-in.')
      }
    } finally {
      setBusy('')
    }
  }

  const showCreated = created && !sandbox

  return (
    <div className="adm-modal-backdrop" role="presentation" onMouseDown={() => !busy && onClose()}>
      <div className="adm-modal" role="dialog" aria-modal="true" aria-label="Pay salary" onMouseDown={(e) => e.stopPropagation()}>
        <div className="adm-modal-head">
          <h2>Seed money</h2>
          <button type="button" className="adm-icon-btn" aria-label="Close" onClick={() => !busy && onClose()}>
            <IconClose size={16} />
          </button>
        </div>
        <div className="adm-modal-body">
          <div className="adm-modal-user">
            <AdminAvatar name={user.user.full_name} email={user.user.email} />
            <div>
              <strong>{user.user.full_name || 'Unnamed'}</strong>
              <span>{user.user.email}</span>
            </div>
          </div>
          {!eligible ? (
            <div className="adm-alert warning">
              Pay-in unavailable: {ineligibleLabel(user.ineligible_reason)}. The customer needs a verified email, approved KYC and an active salary account.
            </div>
          ) : null}
          {error ? <div className="adm-alert danger">{error}</div> : null}
          {pending.length > 0 ? (
            <div className="adm-pending-payins">
              <span className="adm-subhead"><strong>Unfinished pay-ins</strong><span>Finish one to credit the customer.</span></span>
              {pending.map((payin) => (
                <div className="adm-pending-row" key={payin.id}>
                  <div>
                    <strong>{koboToNaira(payin.amount_kobo)}</strong>
                    <em>{payin.reference || payin.id.slice(0, 8)}</em>
                  </div>
                  <div className="adm-modal-actions">
                    {payin.checkout_url ? (
                      <a className="adm-btn secondary sm" href={payin.checkout_url} target="_blank" rel="noreferrer">
                        Open checkout
                      </a>
                    ) : null}
                    {sandbox ? (
                      <button type="button" className="adm-btn primary sm" disabled={busy !== ''} onClick={() => void simulate(payin.id)}>
                        {busy === payin.id ? 'Crediting…' : 'Credit now'}
                      </button>
                    ) : null}
                  </div>
                </div>
              ))}
            </div>
          ) : null}
          {showCreated ? (
            <div className="adm-created-payin">
              <div>
                <span className="adm-muted">Pay-in created</span>
                <strong>{koboToNaira(created.amount_kobo)}</strong>
                <em>{created.reference || created.id.slice(0, 8)}</em>
              </div>
              <div className="adm-modal-actions">
                {created.checkoutUrl ? (
                  <a className="adm-btn secondary" href={created.checkoutUrl} target="_blank" rel="noreferrer">
                    Open checkout
                  </a>
                ) : null}
                {sandbox ? (
                  <button type="button" className="adm-btn primary" disabled={busy !== ''} onClick={() => void simulate(created.id)}>
                    {busy === created.id ? 'Crediting…' : 'Credit now'}
                  </button>
                ) : null}
              </div>
              {!created.checkoutUrl && !sandbox ? (
                <span className="adm-muted">No checkout link is available. Enable live Paystack or sandbox tools to finish it.</span>
              ) : null}
            </div>
          ) : (
            <form onSubmit={submit} className="adm-form-stack">
              <label className="adm-field">
                <span>Amount (₦)</span>
                <input
                  inputMode="decimal"
                  value={amount}
                  disabled={!eligible || busy !== ''}
                  onChange={(e) => setAmount(e.target.value)}
                  placeholder="250,000"
                  required
                />
              </label>
              {sandbox ? (
                <p className="adm-muted adm-modal-note">
                  Sandbox tools are on. The money is test money. The salary is credited to the customer account at once.
                </p>
              ) : null}
              <div className="adm-modal-actions">
                <button type="button" className="adm-btn secondary" onClick={onClose} disabled={busy !== ''}>
                  Cancel
                </button>
                <button type="submit" className="adm-btn primary" disabled={!eligible || busy !== ''}>
                  {busy === 'create' ? 'Creating…' : busy ? 'Crediting…' : sandbox ? 'Seed salary' : 'Create pay-in'}
                </button>
              </div>
            </form>
          )}
        </div>
      </div>
    </div>
  )
}

export type TxDirection = 'in' | 'out'

export function isIncome(tx: Transaction): boolean {
  return tx.type === 'salary' || tx.type === 'wallet_to_salary'
}

export function txStatusLabel(status: string): { tone: string; label: string } {
  switch ((status || '').toLowerCase()) {
    case 'success':
    case 'successful':
    case 'completed':
    case 'paid':
      return { tone: 'success', label: 'Success' }
    case 'pending':
    case 'processing':
    case 'initialized':
      return { tone: 'warning', label: 'Pending' }
    case 'failed':
    case 'reversed':
      return { tone: 'danger', label: 'Failed' }
    default:
      return { tone: 'neutral', label: status ? status[0].toUpperCase() + status.slice(1) : 'Unknown' }
  }
}

export function walletTone(category?: string): 'green' | 'orange' | 'violet' | 'blue' {
  switch ((category || '').toLowerCase()) {
    case 'savings':
    case 'saving':
      return 'green'
    case 'emergency':
      return 'orange'
    case 'investment':
      return 'violet'
    default:
      return 'blue'
  }
}

export function WalletGlyph({ category }: { category?: string }) {
  switch ((category || '').toLowerCase()) {
    case 'savings':
    case 'saving':
      return <IconPlane size={22} />
    case 'emergency':
      return <IconPulse size={22} />
    case 'investment':
      return <IconBriefcase size={22} />
    case 'salary':
      return <IconTransfer size={22} />
    default:
      return <IconWallet size={22} />
  }
}

export function copyText(value: string): Promise<boolean> {
  if (navigator.clipboard?.writeText) {
    return navigator.clipboard.writeText(value).then(() => true).catch(() => false)
  }
  return Promise.resolve(false)
}

export function CheckIcon() {
  return <IconCheck size={14} />
}
