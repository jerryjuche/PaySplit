import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type {
  AdminUserDetail,
  AdminUserListItem,
  Beneficiary,
  SplitRule,
  Transaction,
  Wallet,
} from '../types'
import { formatDate, koboToNaira, titleCase } from '../ui'
import {
  AdminAvatar,
  AdminBreadcrumb,
  AdminStatCard,
  FilterTabs,
  Pagination,
  PaySalaryModal,
  Pill,
  SearchBox,
  WalletGlyph,
  copyText,
  dateTimeRows,
  dayOfMonth,
  ineligibleLabel,
  isIncome,
  ordinal,
  shortId,
  txStatusLabel,
  walletTone,
} from '../components/adminUi'
import {
  IconCheck,
  IconChevronRight,
  IconCopy,
  IconEye,
  IconTrash,
} from '../components/AdminIcons'

const tabs = [
  { key: 'transactions', label: 'Transactions' },
  { key: 'split', label: 'Split' },
  { key: 'wallets', label: 'Wallets' },
  { key: 'beneficiary', label: 'Beneficiary' },
  { key: 'profile', label: 'Profile & Verification' },
]

type TxRow = {
  id: string
  tx: Transaction
  reference: string
  destination: string
  category: string
  walletId: string
  beneficiaryId: string
  income: boolean
  destinationTone: 'blue' | 'orange' | 'green' | 'neutral'
}

function buildRows(detail: AdminUserDetail): TxRow[] {
  const wallets = detail.wallets ?? []
  const beneficiaries = detail.beneficiaries ?? []
  const walletMap = new Map<string, Wallet>(wallets.map((w) => [w.id, w]))
  const benMap = new Map<string, Beneficiary>(beneficiaries.map((b) => [b.id, b]))
  const sender = (detail.salary_payments ?? [])[0]?.sender_name || 'Employer'
  return (detail.transactions ?? []).map((tx) => {
    let destination = tx.memo || titleCase(tx.type)
    let category = titleCase(tx.type)
    let destinationTone: TxRow['destinationTone'] = 'neutral'
    let walletId = ''
    let beneficiaryId = ''
    const income = isIncome(tx)
    if (tx.wallet_id && walletMap.has(tx.wallet_id)) {
      const w = walletMap.get(tx.wallet_id)!
      destination = `${w.name} Wallet`
      category = titleCase(w.category)
      destinationTone = walletTone(w.category) === 'green' ? 'green' : walletTone(w.category) === 'orange' ? 'orange' : 'blue'
      walletId = w.id
    } else if (tx.beneficiary_id && benMap.has(tx.beneficiary_id)) {
      const b = benMap.get(tx.beneficiary_id)!
      destination = `Transfer to ${b.name}`
      category = titleCase(b.category)
      destinationTone = 'orange'
      beneficiaryId = b.id
    } else if (income) {
      destination = tx.type === 'salary' ? `Transfer from ${sender}` : tx.memo || 'Transfer from wallet'
      category = 'Salary'
      destinationTone = 'green'
    }
    return {
      id: tx.id,
      tx,
      reference: tx.reference || tx.id.slice(0, 8),
      destination,
      category,
      walletId,
      beneficiaryId,
      income,
      destinationTone,
    }
  })
}

function ActivityTablePanel({
  title,
  rows,
  filterTabs,
  filterFn,
}: {
  title: string
  rows: TxRow[]
  filterTabs: { key: string; label: string }[]
  filterFn: (row: TxRow, key: string) => boolean
}) {
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState(filterTabs[0]?.key ?? 'all')
  const [page, setPage] = useState(1)
  const [expanded, setExpanded] = useState('')
  const PAGE = 10

  useEffect(() => {
    setPage(1)
  }, [search, filter])

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return rows.filter((row) => {
      if (!filterFn(row, filter)) return false
      if (!q) return true
      const status = txStatusLabel(row.tx.status).label
      return [row.reference, row.destination, row.category, status].join(' ').toLowerCase().includes(q)
    })
  }, [rows, search, filter, filterFn])

  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE))
  const safePage = Math.min(page, pageCount)
  const visible = filtered.slice((safePage - 1) * PAGE, safePage * PAGE)

  return (
    <section className="adm-panel">
      <div className="adm-panel-head">
        <h2>{title}</h2>
        <div className="adm-panel-tools">
          <SearchBox value={search} onChange={setSearch} placeholder="Search" />
          <FilterTabs tabs={filterTabs} value={filter} onChange={setFilter} />
        </div>
      </div>
      {visible.length === 0 ? (
        <div className="adm-empty">No activity found.</div>
      ) : (
        <div className="adm-table-wrap">
          <table className="adm-table tx-table">
            <thead>
              <tr>
                <th>Reference</th>
                <th>Destination</th>
                <th>Category</th>
                <th>Date</th>
                <th>Status</th>
                <th className="right">Amount</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {visible.map((row) => {
                const status = txStatusLabel(row.tx.status)
                const open = expanded === row.id
                return (
                  <FragmentRow
                    key={row.id}
                    row={row}
                    status={status}
                    open={open}
                    onToggle={() => setExpanded(open ? '' : row.id)}
                  />
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <div className="adm-panel-foot">
        <span>
          Showing {visible.length} of {filtered.length} activity entries
        </span>
        <Pagination page={safePage} pageCount={pageCount} onChange={setPage} />
      </div>
    </section>
  )
}

function FragmentRow({
  row,
  status,
  open,
  onToggle,
}: {
  row: TxRow
  status: { tone: string; label: string }
  open: boolean
  onToggle: () => void
}) {
  return (
    <>
      <tr className="adm-clickable-row" onClick={onToggle}>
        <td data-label="" className="adm-mono">{row.reference}</td>
        <td data-label="Destination">
          <span className={`adm-dest-dot tone-${row.destinationTone}`}>
            <IconChevronRight size={11} />
          </span>
          {row.destination}
        </td>
        <td data-label="Category">
          <span className="adm-cat-pill">{row.category}</span>
        </td>
        <td data-label="Date">{dateTimeRows(row.tx.created_at)}</td>
        <td data-label="Status">
          <Pill tone={status.tone}>{status.label}</Pill>
        </td>
        <td data-label="Amount" className={`right adm-amount ${row.income ? 'in' : 'out'}`}>
          {row.income ? '' : '-'}
          {koboToNaira(row.tx.amount_kobo)}
        </td>
        <td className="right">
          <span className={`adm-row-chev ${open ? 'open' : ''}`}>
            <IconChevronRight size={16} />
          </span>
        </td>
      </tr>
      {open ? (
        <tr className="adm-detail-row">
          <td colSpan={7}>
            <div className="adm-tx-detail">
              <div>
                <span>Reference</span>
                <strong title={row.tx.reference || ''}>{shortId(row.tx.reference, 24)}</strong>
              </div>
              <div>
                <span>Provider ref</span>
                <strong title={row.tx.provider_ref || ''}>{shortId(row.tx.provider_ref, 24)}</strong>
              </div>
              <div>
                <span>Type</span>
                <strong>{titleCase(row.tx.type)}</strong>
              </div>
              <div>
                <span>Fee</span>
                <strong>{koboToNaira(row.tx.fee_kobo ?? 0)}</strong>
              </div>
              <div>
                <span>Memo</span>
                <strong title={row.tx.memo || ''}>{row.tx.memo ? shortId(row.tx.memo, 32) : '—'}</strong>
              </div>
              {row.tx.failure_reason ? (
                <div>
                  <span>Failure reason</span>
                  <strong title={row.tx.failure_reason}>{shortId(row.tx.failure_reason, 32)}</strong>
                </div>
              ) : null}
            </div>
          </td>
        </tr>
      ) : null}
    </>
  )
}

function TransactionsTab({ detail }: { detail: AdminUserDetail }) {
  const rows = useMemo(() => buildRows(detail), [detail])
  return (
    <ActivityTablePanel
      title="Financial Activity"
      rows={rows}
      filterTabs={[
        { key: 'all', label: 'All' },
        { key: 'wallet', label: 'Wallet' },
        { key: 'beneficiary', label: 'Beneficiary' },
      ]}
      filterFn={(row, key) => {
        if (key === 'wallet') return Boolean(row.walletId)
        if (key === 'beneficiary') return Boolean(row.beneficiaryId)
        return true
      }}
    />
  )
}

function ruleMethod(rule: SplitRule): string {
  if (rule.allocation_method === 'fixed') return koboToNaira(rule.amount_kobo ?? 0)
  const pct = rule.value_bps / 100
  return `${Number.isInteger(pct) ? pct : pct.toFixed(2)}%`
}

function ruleDestination(rule: SplitRule, detail: AdminUserDetail): string {
  if (rule.destination === 'save' || rule.wallet_id) {
    const wallet = detail.wallets.find((w) => w.id === rule.wallet_id)
    return wallet ? `${wallet.name} (wallet)` : rule.name
  }
  if (rule.account_name) {
    return rule.bank_name ? `${rule.account_name} (${rule.bank_name})` : rule.account_name
  }
  return rule.name
}

function SplitTab({ detail }: { detail: AdminUserDetail }) {
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const allocated = detail.rule_allocated_this_month ?? {}
  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return detail.split_rules.filter((rule) => {
      if (filter === 'active' && rule.status !== 'active') return false
      if (filter === 'paused' && rule.status !== 'paused') return false
      if (!q) return true
      return [rule.name, ruleDestination(rule, detail), ruleMethod(rule)].join(' ').toLowerCase().includes(q)
    })
  }, [detail, search, filter])

  return (
    <section className="adm-panel">
      <div className="adm-panel-head">
        <h2>All Split Rules</h2>
        <div className="adm-panel-tools">
          <SearchBox value={search} onChange={setSearch} placeholder="Search" />
          <FilterTabs
            tabs={[
              { key: 'all', label: 'All' },
              { key: 'active', label: 'Active' },
              { key: 'paused', label: 'Paused' },
            ]}
            value={filter}
            onChange={setFilter}
          />
        </div>
      </div>
      {filtered.length === 0 ? (
        <div className="adm-empty">No split rules found.</div>
      ) : (
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>Rule Name</th>
                <th>Destination</th>
                <th>Method</th>
                <th>Date Created</th>
                <th className="right">Allocated This Month</th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((rule) => (
                <tr key={rule.id}>
                  <td data-label="" className="adm-strong">{rule.name}</td>
                  <td data-label="Destination">
                    {ruleDestination(rule, detail)}
                    {rule.status !== 'active' ? (
                      <span className="adm-sub">{titleCase(rule.status)}</span>
                    ) : null}
                  </td>
                  <td data-label="Method">{ruleMethod(rule)}</td>
                  <td data-label="Date created">{dateTimeRows(rule.created_at)}</td>
                  <td data-label="Allocated this month" className="right adm-strong">
                    {allocated[rule.id] != null ? koboToNaira(allocated[rule.id]) : '—'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="adm-panel-foot">
        <span>
          Showing {filtered.length} of {detail.split_rules.length} activity entries
        </span>
      </div>
    </section>
  )
}

function WalletsTab({ detail }: { detail: AdminUserDetail }) {
  const rows = useMemo(() => buildRows(detail), [detail])
  const walletRows = useMemo(
    () => rows.filter((row) => Boolean(row.walletId) || row.tx.type === 'salary'),
    [rows],
  )

  return (
    <div className="adm-stack">
      {detail.wallets.length === 0 ? (
        <div className="adm-panel">
          <div className="adm-empty">This customer has no wallets yet.</div>
        </div>
      ) : (
        <div className="adm-wallet-grid">
          {detail.wallets.map((wallet) => {
            const tone = walletTone(wallet.category)
            const target = wallet.target_amount_kobo
            const pct = target > 0 ? Math.min(100, Math.round((wallet.balance_kobo / target) * 100)) : 0
            return (
              <div key={wallet.id} className={`adm-wallet-card tone-${tone}`}>
                <div className="adm-wallet-top">
                  <div className="adm-wallet-id">
                    <span className={`adm-wallet-tile tone-${tone}`}>
                      <WalletGlyph category={wallet.category} />
                    </span>
                    <div>
                      <strong>{wallet.name}</strong>
                      <span>{titleCase(wallet.category)}</span>
                    </div>
                  </div>
                  <strong className="adm-wallet-balance">{koboToNaira(wallet.balance_kobo)}</strong>
                </div>
                <div className="adm-wallet-target">
                  <span>
                    Target: {target > 0 ? koboToNaira(target) : 'No target set'}
                  </span>
                  {target > 0 ? <strong>{pct}%</strong> : null}
                </div>
                <div className="adm-progress">
                  <span style={{ width: `${pct}%` }} />
                </div>
                <div className="adm-wallet-created">Created: {formatDate(wallet.created_at)}</div>
              </div>
            )
          })}
        </div>
      )}
      <ActivityTablePanel
        title="All Wallet Activity"
        rows={walletRows}
        filterTabs={[
          { key: 'all', label: 'All' },
          { key: 'in', label: 'Money in' },
          { key: 'out', label: 'Money out' },
        ]}
        filterFn={(row, key) => {
          if (key === 'in') return row.income
          if (key === 'out') return !row.income
          return true
        }}
      />
    </div>
  )
}

function BeneficiaryTab({
  detail,
  onDelete,
  deletingId,
}: {
  detail: AdminUserDetail
  onDelete: (beneficiary: Beneficiary) => void
  deletingId: string
}) {
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const [expanded, setExpanded] = useState('')
  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return detail.beneficiaries.filter((b) => {
      if (filter === 'active' && !b.has_active_rule) return false
      if (filter === 'paused' && b.linked_rule?.status !== 'paused') return false
      if (!q) return true
      return [b.name, b.bank_name, b.account_number, b.category].join(' ').toLowerCase().includes(q)
    })
  }, [detail.beneficiaries, search, filter])

  return (
    <section className="adm-panel">
      <div className="adm-panel-head">
        <h2>All Beneficiary</h2>
        <div className="adm-panel-tools">
          <SearchBox value={search} onChange={setSearch} placeholder="Search" />
          <FilterTabs
            tabs={[
              { key: 'all', label: 'All' },
              { key: 'active', label: 'Active' },
              { key: 'paused', label: 'Paused' },
            ]}
            value={filter}
            onChange={setFilter}
          />
        </div>
      </div>
      {filtered.length === 0 ? (
        <div className="adm-empty">No beneficiaries found.</div>
      ) : (
        <div className="adm-table-wrap">
          <table className="adm-table">
            <thead>
              <tr>
                <th>Recipient / Entity</th>
                <th>Bank Name</th>
                <th>Account Number</th>
                <th>Category</th>
                <th>Next split</th>
                <th className="right">Action</th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((b) => {
                const open = expanded === b.id
                return (
                  <BeneficiaryRow
                    key={b.id}
                    beneficiary={b}
                    open={open}
                    deleting={deletingId === b.id}
                    onToggle={() => setExpanded(open ? '' : b.id)}
                    onDelete={() => onDelete(b)}
                  />
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <div className="adm-panel-foot">
        <span>
          Showing {filtered.length} of {detail.beneficiaries.length} activity entries
        </span>
      </div>
    </section>
  )
}

function BeneficiaryRow({
  beneficiary: b,
  open,
  deleting,
  onToggle,
  onDelete,
}: {
  beneficiary: Beneficiary
  open: boolean
  deleting: boolean
  onToggle: () => void
  onDelete: () => void
}) {
  return (
    <>
      <tr>
        <td data-label="" className="adm-strong">{b.name}</td>
        <td data-label="Bank name">{b.bank_name || '—'}</td>
        <td data-label="Account number" className="adm-mono">{b.account_number || '—'}</td>
        <td data-label="Category">
          <span className="adm-cat-pill">{titleCase(b.category)}</span>
        </td>
        <td data-label="Next split" className="adm-strong">{b.next_split_date ? dayOfMonth(b.next_split_date) : '—'}</td>
        <td data-label="Action" className="right">
          <div className="adm-row-actions">
            <button type="button" className="adm-eye" aria-label={`View ${b.name}`} onClick={onToggle}>
              <IconEye size={18} />
            </button>
            <button
              type="button"
              className="adm-eye danger"
              aria-label={`Delete ${b.name}`}
              title="Delete beneficiary"
              disabled={deleting}
              onClick={onDelete}
            >
              <IconTrash size={17} />
            </button>
          </div>
        </td>
      </tr>
      {open ? (
        <tr className="adm-detail-row">
          <td colSpan={6}>
            <div className="adm-tx-detail">
              <div>
                <span>Account name</span>
                <strong>{b.account_name || '—'}</strong>
              </div>
              <div>
                <span>Narration</span>
                <strong title={b.narration || ''}>{b.narration ? shortId(b.narration, 32) : '—'}</strong>
              </div>
              <div>
                <span>Linked rule</span>
                <strong>{b.linked_rule ? b.linked_rule.name : 'No linked rule'}</strong>
              </div>
              <div>
                <span>Rule status</span>
                <strong>{b.linked_rule ? titleCase(b.linked_rule.status) : '—'}</strong>
              </div>
            </div>
          </td>
        </tr>
      ) : null}
    </>
  )
}

function ProfileTab({
  detail,
  sandbox,
  busy,
  onApprove,
}: {
  detail: AdminUserDetail
  sandbox: boolean
  busy: string
  onApprove: () => void
}) {
  const [copied, setCopied] = useState(false)
  const user = detail.user
  const account = detail.virtual_account
  const records = detail.kyc_records ?? []
  const idRecord = records.find((rec) => {
    const t = String(rec.id_type || '').toLowerCase()
    return t === 'bvn' || t === 'nin'
  })
  const idText = idRecord
    ? `${String(idRecord.id_type || 'ID').toUpperCase()} ••••••${String(idRecord.id_last4 || '')}`
    : '—'

  async function handleCopy() {
    if (!account?.account_number) return
    const ok = await copyText(account.account_number)
    if (ok) {
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    }
  }

  return (
    <div className="adm-profile-grid">
      <div className="adm-stack">
        <section className="adm-panel pad">
          <h2 className="adm-section-h">Account Details</h2>
          <div className="adm-detail-box">
            {account ? (
              <>
                <div className="adm-account-number-row">
                  <div>
                    <span className="adm-label">Account Number:</span>
                    <strong className="adm-account-number">{account.account_number}</strong>
                  </div>
                  <button type="button" className="adm-copy-btn" onClick={() => void handleCopy()} aria-label="Copy account number">
                    {copied ? <IconCheck size={18} /> : <IconCopy size={18} />}
                  </button>
                </div>
                <div className="adm-kv">
                  <span className="adm-label">Account Name:</span>
                  <strong>{account.account_name || '—'}</strong>
                </div>
                <div className="adm-kv">
                  <span className="adm-label">Bank Name:</span>
                  <strong>{account.bank_name || '—'}</strong>
                </div>
              </>
            ) : (
              <span className="adm-muted">No salary account has been provisioned.</span>
            )}
          </div>

          <h2 className="adm-section-h adm-gap-top">Other Details</h2>
          <div className="adm-detail-box">
            <div className="adm-kv">
              <span className="adm-label">Salary Amount</span>
              <strong>{user.monthly_salary_kobo ? koboToNaira(user.monthly_salary_kobo) : '—'}</strong>
            </div>
            <div className="adm-kv">
              <span className="adm-label">Phone Number:</span>
              <strong>{user.phone || '—'}</strong>
            </div>
            <div className="adm-kv">
              <span className="adm-label">Government ID / BVN / NIN:</span>
              <strong>{idText}</strong>
            </div>
          </div>
        </section>
      </div>

      <section className="adm-panel pad">
        <div className="adm-panel-head bare">
          <h2>KYC Verification Checklist:</h2>
          {sandbox && user.kyc_status !== 'approved' ? (
            <button type="button" className="adm-btn primary sm" onClick={onApprove} disabled={busy !== ''}>
              {busy === 'kyc' ? 'Approving…' : 'Approve KYC'}
            </button>
          ) : null}
        </div>
        <div className="adm-detail-box">
          {records.length === 0 ? (
            <span className="adm-muted">No KYC records have been submitted yet.</span>
          ) : (
            records.map((rec, index) => {
              const idType = String(rec.id_type || '').toLowerCase()
              const title =
                idType === 'selfie' || idType === 'liveness' || idType === 'biometrics'
                  ? 'Biometric Selfie'
                  : String(rec.id_type || 'ID').toUpperCase()
              const status = String(rec.status || 'pending')
              const approved = status === 'approved' || status === 'verified' || status === 'success'
              return (
                <div className="adm-kyc-row" key={`${idType}-${index}`}>
                  <div>
                    <strong>{title}</strong>
                    <span>Submitted: {formatDate(String(rec.created_at || ''))}</span>
                  </div>
                  <div className="adm-kyc-right">
                    <Pill tone={approved ? 'success' : txStatusLabel(status).tone}>
                      {approved ? 'Approved' : txStatusLabel(status).label}
                    </Pill>
                    <span className="adm-sub">
                      by: {rec.provider ? titleCase(String(rec.provider)) : 'Automated Liveness AI'}
                    </span>
                  </div>
                </div>
              )
            })
          )}
          <div className="adm-kyc-row">
            <div>
              <strong>Email verification</strong>
              <span>Verified: {formatDate(user.created_at)}</span>
            </div>
            <div className="adm-kyc-right">
              <Pill tone={user.email_verified ? 'success' : 'warning'}>
                {user.email_verified ? 'Approved' : 'Pending'}
              </Pill>
            </div>
          </div>
        </div>
      </section>
    </div>
  )
}

export function AdminUserDetailPage() {
  const { id = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const tab = tabs.some((t) => t.key === params.get('tab')) ? (params.get('tab') as string) : 'transactions'
  const [detail, setDetail] = useState<AdminUserDetail | null>(null)
  const [sandbox, setSandbox] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState('')
  const [deletingId, setDeletingId] = useState('')
  const [deletingUser, setDeletingUser] = useState(false)
  const [seedOpen, setSeedOpen] = useState(false)
  const navigate = useNavigate()

  async function load() {
    try {
      const [res, statusRes] = await Promise.all([
        api.adminUser(id),
        api.systemStatus().catch(() => null),
      ])
      const normalized = res.user
      normalized.wallets = normalized.wallets ?? []
      normalized.beneficiaries = normalized.beneficiaries ?? []
      normalized.split_rules = normalized.split_rules ?? []
      normalized.transactions = normalized.transactions ?? []
      normalized.salary_payments = normalized.salary_payments ?? []
      normalized.kyc_records = normalized.kyc_records ?? []
      normalized.split_runs = normalized.split_runs ?? []
      if (!normalized.rule_allocated_this_month) normalized.rule_allocated_this_month = {}
      setDetail(normalized)
      setSandbox(Boolean(statusRes?.sandbox_tools_enabled))
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the customer.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    setLoading(true)
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [id])

  useLiveEvent(() => {
    void load()
  }, 'admin.updated')

  async function approveKYC() {
    if (!detail) return
    if (!window.confirm(`Approve KYC for ${detail.user.email}?`)) return
    setError('')
    setNotice('')
    setBusy('kyc')
    try {
      const res = await api.adminApproveKYC(detail.user.id)
      setNotice(res.status === 'already_approved' ? 'Customer is already approved.' : 'KYC approved.')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not approve KYC.')
    } finally {
      setBusy('')
    }
  }

  async function deleteUser() {
    if (!detail) return
    if (!window.confirm(`Delete user ${detail.user.full_name || detail.user.email}? Their account, wallets, rules and beneficiaries will be removed. Financial history is retained.`)) return
    setError('')
    setNotice('')
    setDeletingUser(true)
    try {
      await api.adminDeleteUser(detail.user.id)
      navigate('/admin/users')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the user.')
    } finally {
      setDeletingUser(false)
    }
  }

  async function deleteBeneficiary(beneficiary: Beneficiary) {
    if (!detail) return
    if (
      !window.confirm(
        `Delete beneficiary ${beneficiary.name}? Any active split rules linked to this account will be paused.`,
      )
    ) {
      return
    }
    setError('')
    setNotice('')
    setDeletingId(beneficiary.id)
    try {
      await api.adminDeleteBeneficiary(detail.user.id, beneficiary.id)
      setNotice('Beneficiary deleted.')
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the beneficiary.')
    } finally {
      setDeletingId('')
    }
  }

  function selectTab(key: string) {
    const next = new URLSearchParams(params)
    next.set('tab', key)
    setParams(next, { replace: true })
  }

  if (loading && !detail) {
    return (
      <div className="adm-page">
        <div className="adm-loading">
          <span className="adm-spinner" /> Loading customer…
        </div>
      </div>
    )
  }

  if (!detail) {
    return (
      <div className="adm-page">
        <div className="adm-page-title">
          <h1>Users</h1>
          <AdminBreadcrumb
            items={[
              { label: 'Dashboard', to: '/admin' },
              { label: 'Manage Users', to: '/admin/users' },
              { label: 'Not found' },
            ]}
          />
        </div>
        <div className="adm-alert danger">{error || 'Could not load this customer.'}</div>
        <Link to="/admin/users" className="adm-btn secondary">
          Back to Manage Users
        </Link>
      </div>
    )
  }

  const user = detail.user
  const name = user.full_name || user.email
  const approved = user.kyc_status === 'approved'
  const walletTotal = detail.wallets.reduce((sum, w) => sum + (w.balance_kobo ?? 0), 0)
  const categories = new Set(detail.beneficiaries.map((b) => b.category).filter(Boolean))
  const activeRules = detail.split_rules.filter((rule) => rule.status === 'active').length
  const vaStatus = detail.virtual_account?.status ?? 'none'
  const ineligibleReason =
    user.kyc_status !== 'approved'
      ? 'kyc_not_verified'
      : vaStatus !== 'active'
        ? 'va_not_active'
        : !user.email_verified
          ? 'email_not_verified'
          : ''
  const seedUser: AdminUserListItem = {
    user,
    va_status: vaStatus,
    virtual_account_number: detail.virtual_account?.account_number,
    virtual_bank_name: detail.virtual_account?.bank_name,
    payin_eligible: ineligibleReason === '',
    ineligible_reason: ineligibleReason,
    last_salary_paid_at: detail.salary_payments[0]?.received_at,
  }

  return (
    <div className="adm-page">
      <div className="adm-page-title adm-page-title-row">
        <div>
          <h1>Users</h1>
          <AdminBreadcrumb
            items={[
              { label: 'Dashboard', to: '/admin' },
              { label: 'Manage Users', to: '/admin/users' },
              { label: name },
            ]}
          />
        </div>
        <div className="adm-title-actions">
          {!seedUser.payin_eligible ? (
            <span className="adm-seed-hint">Seed money needs: {ineligibleLabel(seedUser.ineligible_reason)}</span>
          ) : null}
          <button
            type="button"
            className="adm-btn primary sm"
            disabled={!seedUser.payin_eligible}
            title={seedUser.payin_eligible ? 'Seed salary for this customer' : ineligibleLabel(seedUser.ineligible_reason)}
            onClick={() => setSeedOpen(true)}
          >
            Seed money
          </button>
          <button
            type="button"
            className="adm-btn danger sm"
            disabled={deletingUser}
            onClick={() => void deleteUser()}
          >
            {deletingUser ? 'Deleting…' : 'Delete user'}
          </button>
        </div>
      </div>

      {notice ? <div className="adm-alert success">{notice}</div> : null}
      {error ? <div className="adm-alert danger">{error}</div> : null}

      <section className="adm-user-hero">
        <AdminAvatar name={user.full_name} email={user.email} size="lg" />
        <div className="adm-user-hero-text">
          <div className="adm-user-hero-name">
            <h2>{user.full_name || 'Unnamed'}</h2>
            <Pill tone={approved ? 'success-soft' : 'warning'}>
              {approved ? 'Verified' : titleCase(user.kyc_status || 'Unverified')}
            </Pill>
          </div>
          <div className="adm-user-hero-meta">
            <span>{user.email}</span>
            <span>Country: {user.country || '—'}</span>
            <span>Joined: {formatDate(user.created_at)}</span>
          </div>
        </div>
      </section>

      <div className="adm-stat-grid four">
        <AdminStatCard
          label="Active Wallet"
          value={detail.wallets.length}
          note={`Cumulative balance: NGN ${walletTotal.toLocaleString('en-NG', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`}
          to={`/admin/users/${user.id}?tab=wallets`}
          tone="blue"
        />
        <AdminStatCard
          label="Saved Beneficiaries"
          value={detail.beneficiaries.length}
          note={`Across ${categories.size} categor${categories.size === 1 ? 'y' : 'ies'}`}
          to={`/admin/users/${user.id}?tab=beneficiary`}
          tone="blue"
        />
        <AdminStatCard
          label="Active Split Rule"
          value={activeRules}
          to={`/admin/users/${user.id}?tab=split`}
          tone="blue"
        />
        <AdminStatCard
          label="Expected Salary Date"
          value={user.expected_salary_day ? `${ordinal(user.expected_salary_day)} of month` : 'Not set'}
          to={`/admin/users/${user.id}?tab=profile`}
          tone="blue"
        />
      </div>

      <div className="adm-tabs" role="tablist" aria-label="Customer sections">
        {tabs.map((item) => (
          <button
            key={item.key}
            type="button"
            role="tab"
            aria-selected={tab === item.key}
            className={tab === item.key ? 'active' : ''}
            onClick={() => selectTab(item.key)}
          >
            {item.label}
          </button>
        ))}
      </div>

      {tab === 'transactions' ? <TransactionsTab detail={detail} /> : null}
      {tab === 'split' ? <SplitTab detail={detail} /> : null}
      {tab === 'wallets' ? <WalletsTab detail={detail} /> : null}
      {tab === 'beneficiary' ? (
        <BeneficiaryTab detail={detail} onDelete={(b) => void deleteBeneficiary(b)} deletingId={deletingId} />
      ) : null}
      {tab === 'profile' ? (
        <ProfileTab detail={detail} sandbox={sandbox} busy={busy} onApprove={() => void approveKYC()} />
      ) : null}

      {seedOpen ? (
        <PaySalaryModal
          user={seedUser}
          onClose={() => setSeedOpen(false)}
          onDone={(message) => {
            setNotice(message)
            void load()
          }}
        />
      ) : null}
    </div>
  )
}
