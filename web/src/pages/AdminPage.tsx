import { useEffect, useMemo, useRef, useState } from 'react'
import { ApiError, api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type {
  AdminOverview,
  AdminRunSummary,
  AdminTransaction,
  AdminTransfer,
  AdminUserDetail,
  AdminUserListItem,
  PayinIntent,
  ReconciliationSummary,
  SplitRun,
  User,
  VirtualAccount,
} from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Empty,
  Field,
  Input,
  Loading,
  PageHeader,
  Select,
  Stat,
  StatusBadge,
  formatDate,
  formatDateTime,
  koboToNaira,
  nairaToKobo,
  titleCase,
} from '../ui'

const kycFilters = [
  { value: '', label: 'All KYC' },
  { value: 'not_started', label: 'Not started' },
  { value: 'in_progress', label: 'In progress' },
  { value: 'pending_review', label: 'Pending review' },
  { value: 'action_required', label: 'Action required' },
  { value: 'approved', label: 'Approved' },
  { value: 'rejected', label: 'Rejected' },
  { value: 'reverification_required', label: 'Reverification required' },
]

const payoutFilters = [
  { value: '', label: 'All statuses' },
  { value: 'pending', label: 'Pending' },
  { value: 'processing', label: 'Processing' },
  { value: 'succeeded', label: 'Succeeded' },
  { value: 'failed', label: 'Failed' },
  { value: 'reversed', label: 'Reversed' },
]

function ineligibleLabel(reason?: string) {
  switch (reason) {
    case 'email_not_verified':
      return 'Email not verified'
    case 'kyc_not_verified':
      return 'KYC not approved'
    case 'va_not_active':
      return 'No active salary account'
    default:
      return reason ? titleCase(reason) : 'Not eligible'
  }
}

function payinEligibility(user: User, account?: VirtualAccount) {
  if (!user.email_verified) return { ok: false, reason: 'Email not verified' }
  if (user.kyc_status !== 'approved') return { ok: false, reason: 'KYC not approved' }
  if (!account || account.status !== 'active') return { ok: false, reason: 'No active salary account' }
  return { ok: true, reason: '' }
}

function recordText(record: Record<string, unknown>, key: string) {
  const value = record[key]
  if (value === null || value === undefined || value === '') return '—'
  return String(value)
}

function allocationLabel(rule: AdminUserDetail['split_rules'][number]) {
  return rule.allocation_method === 'fixed'
    ? koboToNaira(rule.amount_kobo ?? 0)
    : `${(rule.value_bps / 100).toFixed(2)}%`
}

export function AdminPage() {
  const { user, refreshUser } = useAuth()
  if (user?.must_change_password) {
    return <AdminChangePassword onChanged={() => refreshUser()} />
  }
  return <AdminConsole />
}

function AdminChangePassword({ onChanged }: { onChanged: () => Promise<unknown> }) {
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
    <>
      <PageHeader
        eyebrow="Admin"
        title="Change your password"
        description="Your admin account uses a seeded password. Set a new password to open the console."
      />
      {error ? <Alert tone="danger">{error}</Alert> : null}
      <Card title="New password" className="narrow-card">
        <form onSubmit={submit} className="stack">
          <Field label="Current password">
            <Input
              type="password"
              autoComplete="current-password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              required
            />
          </Field>
          <Field label="New password" hint="At least 8 characters.">
            <Input
              type="password"
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              required
            />
          </Field>
          <Field label="Confirm new password">
            <Input
              type="password"
              autoComplete="new-password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              required
            />
          </Field>
          <Button type="submit" loading={busy}>
            Save password
          </Button>
        </form>
      </Card>
    </>
  )
}

function AdminConsole() {
  const [overview, setOverview] = useState<AdminOverview | null>(null)
  const [users, setUsers] = useState<AdminUserListItem[]>([])
  const [payins, setPayins] = useState<PayinIntent[]>([])
  const [payouts, setPayouts] = useState<AdminTransfer[]>([])
  const [runs, setRuns] = useState<AdminRunSummary[]>([])
  const [adminTxns, setAdminTxns] = useState<AdminTransaction[]>([])
  const [reconciliation, setReconciliation] = useState<ReconciliationSummary | null>(null)
  const [query, setQuery] = useState('')
  const [txQuery, setTxQuery] = useState('')
  const [kycFilter, setKycFilter] = useState('')
  const [payoutFilter, setPayoutFilter] = useState('')
  const [selected, setSelected] = useState<AdminUserDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [detailLoading, setDetailLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [payinAmount, setPayinAmount] = useState('')
  const [payinCreated, setPayinCreated] = useState<{ payin: PayinIntent; checkoutUrl: string } | null>(null)
  const [sandboxEnabled, setSandboxEnabled] = useState(false)
  const [lastLoaded, setLastLoaded] = useState('')
  const [runDetailId, setRunDetailId] = useState('')
  const [runDetail, setRunDetail] = useState<SplitRun | null>(null)
  const [runLoading, setRunLoading] = useState(false)
  const payinKeyRef = useRef('')

  async function load() {
    try {
      const [ovRes, usersRes, payinRes, payoutRes, runsRes, txRes, statusRes, reconRes] = await Promise.all([
        api.adminOverview(),
        api.adminUsers({ q: query.trim(), kyc_status: kycFilter, limit: 100 }),
        api.adminPayins(),
        api.adminPayouts({ status: payoutFilter, limit: 100 }),
        api.adminRuns({ limit: 50 }),
        api.adminTransactions({ q: txQuery.trim(), limit: 100 }),
        api.systemStatus().catch(() => null),
        api.adminReconciliation().catch(() => null),
      ])
      setOverview(ovRes.overview)
      setUsers(usersRes.users)
      setPayins(payinRes.payins)
      setPayouts(payoutRes.payouts)
      setRuns(runsRes.runs)
      setAdminTxns(txRes.transactions)
      setReconciliation(reconRes?.reconciliation ?? null)
      setSandboxEnabled(Boolean(statusRes?.sandbox_tools_enabled))
      setLastLoaded(new Date().toISOString())
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the admin console.')
    } finally {
      setLoading(false)
    }
  }

  async function refreshSelected(userId: string) {
    try {
      const res = await api.adminUser(userId)
      setSelected((current) => (current && current.user.id === userId ? res.user : current))
    } catch {
      // Keep the open panel if the live refresh fails.
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent(() => {
    void load()
    if (selected) void refreshSelected(selected.user.id)
  }, 'admin.updated')

  async function fetchUsers(q: string, kyc: string) {
    setError('')
    try {
      const res = await api.adminUsers({ q: q.trim(), kyc_status: kyc, limit: 100 })
      setUsers(res.users)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not search customers.')
    }
  }

  async function searchUsers(event?: React.FormEvent) {
    event?.preventDefault()
    await fetchUsers(query, kycFilter)
  }

  async function changePayoutFilter(value: string) {
    setPayoutFilter(value)
    setError('')
    try {
      const res = await api.adminPayouts({ status: value, limit: 100 })
      setPayouts(res.payouts)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load payouts.')
    }
  }

  async function searchAdminTransactions(event?: React.FormEvent) {
    event?.preventDefault()
    setError('')
    try {
      const res = await api.adminTransactions({ q: txQuery.trim(), limit: 100 })
      setAdminTxns(res.transactions)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not search transactions.')
    }
  }

  async function openCustomer(userId: string) {
    setError('')
    setNotice('')
    setPayinCreated(null)
    setPayinAmount('')
    setRunDetailId('')
    setRunDetail(null)
    payinKeyRef.current = ''
    setDetailLoading(true)
    try {
      const res = await api.adminUser(userId)
      setSelected(res.user)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the customer.')
    } finally {
      setDetailLoading(false)
    }
  }

  async function approveKYC() {
    if (!selected) return
    if (!window.confirm(`Approve KYC for ${selected.user.email}?`)) return
    setError('')
    setNotice('')
    setBusy('kyc')
    try {
      	      const res = await api.adminApproveKYC(selected.user.id)
	      const userId = selected.user.id
	      setNotice(res.status === 'already_approved' ? 'Customer is already approved.' : 'KYC approved.')
	      await load()
	      await openCustomerKeepingNotice(userId)
    } catch (err) {
      if (err instanceof ApiError && err.code === 'sandbox_disabled') setSandboxEnabled(false)
      setError(err instanceof Error ? err.message : 'Could not approve KYC.')
    } finally {
      setBusy('')
    }
  }

  async function openCustomerKeepingNotice(userId: string) {
    try {
      const res = await api.adminUser(userId)
      setSelected(res.user)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the customer.')
    }
  }

  async function createPayin() {
    if (!selected) return
    const amount = nairaToKobo(payinAmount)
    if (amount <= 0) {
      setError('Enter a pay-in amount greater than zero.')
      return
    }
    setError('')
    setNotice('')
    setBusy('payin')
    try {
      if (!payinKeyRef.current) payinKeyRef.current = crypto.randomUUID()
      const res = await api.adminCreatePayin(selected.user.id, amount, payinKeyRef.current)
      payinKeyRef.current = ''
      const checkoutUrl = res.checkout_url || res.payin.checkout_url || ''
      setPayinCreated({ payin: res.payin, checkoutUrl })
      setNotice(
        checkoutUrl
          ? 'Pay-in created. Open the checkout to complete payment.'
          : sandboxEnabled
            ? 'Pay-in created. Simulate payment to credit the salary account.'
            : 'Pay-in created, but the provider did not return a checkout link.',
      )
      await load()
      await refreshSelected(selected.user.id)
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

  async function simulatePayin(id: string) {
    if (!window.confirm('Simulate a successful Paystack payment for this pay-in? This will credit salary.')) return
    setError('')
    setNotice('')
    setBusy(id)
    const selectedId = selected?.user.id
    try {
      await api.adminSimulatePayin(id)
      setPayinCreated((current) => (current && current.payin.id === id ? null : current))
      await load()
      if (selectedId) await refreshSelected(selectedId)
      setNotice('Pay-in marked paid and salary credited.')
    } catch (err) {
      if (err instanceof ApiError && err.code === 'sandbox_disabled') setSandboxEnabled(false)
      if (err instanceof ApiError && err.code === 'already_paid') {
        await load()
        if (selectedId) await refreshSelected(selectedId)
      }
      setError(err instanceof Error ? err.message : 'Could not simulate the pay-in.')
    } finally {
      setBusy('')
    }
  }

  async function repairRuns() {
    if (!window.confirm('Recompute every split run status from its allocations?')) return
    setError('')
    setNotice('')
    setBusy('repair')
    try {
      const res = await api.adminRepairRuns()
      setNotice(`Recomputed ${res.repaired} split run${res.repaired === 1 ? '' : 's'}.`)
      await load()
      if (selected) await refreshSelected(selected.user.id)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not repair split runs.')
    } finally {
      setBusy('')
    }
  }

  async function toggleRun(runId: string) {
    if (runDetailId === runId) {
      setRunDetailId('')
      setRunDetail(null)
      return
    }
    setRunLoading(true)
    setError('')
    try {
      const res = await api.adminRunDetail(runId)
      setRunDetail(res.run)
      setRunDetailId(runId)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the split run.')
    } finally {
      setRunLoading(false)
    }
  }

  const filtered = useMemo(
    () => users.filter((item) => !kycFilter || item.user.kyc_status === kycFilter),
    [users, kycFilter],
  )

  if (loading) return <Loading label="Loading admin console…" />

  const eligibleUsers = users.filter((item) => item.payin_eligible)
  const selectedEligibility = selected ? payinEligibility(selected.user, selected.virtual_account) : null
  const payinAmountKobo = nairaToKobo(payinAmount)
  const pendingPayouts = reconciliation ? reconciliation.pending_transfers + reconciliation.processing_transfers : null

  return (
    <>
      <PageHeader
        eyebrow="Admin"
        title="Operations console"
        description="Customers, pay-ins, payouts and split health."
        action={
          <Button variant="secondary" onClick={() => void load()}>
            Refresh data
          </Button>
        }
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}

      <div className="stats-grid four">
        <Stat label="Customers" value={overview?.total_users ?? 0} note="All customer accounts" />
        <Stat label="KYC approved" value={overview?.verified_users ?? 0} note="Approved identities" tone="accent" />
        <Stat label="Unverified" value={overview?.unverified_users ?? 0} note="Pending KYC" />
        <Stat
          label="Salary processed"
          value={koboToNaira(overview?.total_salary_paid_in_kobo ?? 0)}
          note="Total processed"
        />
      </div>

      <div className="grid admin-layout">
        <div className="stack gap">
          <Card
            title="Customers"
            action={
              <form className="filter-row" onSubmit={searchUsers}>
                <Input
                  placeholder="Search email or name"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                />
                <Select
                  value={kycFilter}
                  onChange={(e) => {
                    const value = e.target.value
                    setKycFilter(value)
                    void fetchUsers(query, value)
                  }}
                >
                  {kycFilters.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </Select>
                <Button type="submit" variant="secondary">
                  Search
                </Button>
              </form>
            }
          >
            {filtered.length === 0 ? (
              <Empty title="No customers found" message="Try a different search or KYC filter." />
            ) : (
              <div className="table-wrap scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Customer</th>
                      <th>KYC</th>
                      <th>Salary account</th>
                      <th>Pay-in</th>
                      <th className="right">Created</th>
                    </tr>
                  </thead>
                  <tbody>
                    {filtered.map((item) => (
                      <tr
                        key={item.user.id}
                        className={`clickable ${selected?.user.id === item.user.id ? 'selected-row' : ''}`}
                        onClick={() => void openCustomer(item.user.id)}
                      >
                        <td data-label="Customer">
                          <strong>{item.user.full_name || 'Unnamed'}</strong>
                          <div className="muted small">{item.user.email}</div>
                        </td>
                        <td data-label="KYC"><StatusBadge status={item.user.kyc_status} /></td>
                        <td data-label="Salary account"><StatusBadge status={item.va_status || 'none'} /></td>
                        <td data-label="Pay-in">
                          {item.payin_eligible ? (
                            <Badge tone="success">Eligible</Badge>
                          ) : (
                            <span className="muted small">{ineligibleLabel(item.ineligible_reason)}</span>
                          )}
                        </td>
                        <td data-label="Created" className="right muted">{formatDate(item.user.created_at)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>

          <Card title="Pay-ins">
            {payins.length === 0 ? (
              <Empty title="No pay-ins yet" message="Create one from a customer panel to start salary processing." />
            ) : (
              <div className="table-wrap scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Reference</th>
                      <th>Customer</th>
                      <th>Status</th>
                      <th className="right">Amount</th>
                      <th className="right">Created</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {payins.map((payin) => {
                      const user = users.find((item) => item.user.id === payin.user_id)?.user
                      const checkoutUrl = payin.checkout_url || ''
                      const customerName = payin.user_name || user?.full_name || payin.user_id.slice(0, 8)
                      const customerEmail = payin.user_email || user?.email || ''
                      const rowBusy = busy === payin.id
                      return (
                        <tr key={payin.id}>
                          <td data-label="Reference" className="mono small">{payin.reference || payin.id.slice(0, 8)}</td>
                          <td data-label="Customer">
                            <div>{customerName}</div>
                            <div className="muted tiny break">{customerEmail}</div>
                          </td>
                          <td data-label="Status"><StatusBadge status={payin.status} /></td>
                          <td data-label="Amount" className="right strong">{koboToNaira(payin.amount_kobo)}</td>
                          <td data-label="Created" className="right muted">{formatDate(payin.created_at)}</td>
                          <td data-label="Actions" className="right">
                            {payin.status === 'paid' ? (
                              <span className="muted tiny">Completed</span>
                            ) : payin.status === 'failed' ? (
                              <span className="muted tiny">Not started</span>
                            ) : (
                              <div className="row gap end admin-row-actions">
                                {checkoutUrl ? (
                                  <a href={checkoutUrl} target="_blank" rel="noreferrer" className="btn btn-ghost">
                                    Open checkout
                                  </a>
                                ) : null}
                                {sandboxEnabled ? (
                                  <Button
                                    variant="ghost"
                                    onClick={() => void simulatePayin(payin.id)}
                                    loading={rowBusy}
                                    disabled={busy !== '' && !rowBusy}
                                  >
                                    Simulate
                                  </Button>
                                ) : null}
                                {!checkoutUrl && !sandboxEnabled ? (
                                  <span className="muted tiny">No checkout link</span>
                                ) : null}
                              </div>
                            )}
                          </td>
                        </tr>
                      )
                    })}
                  </tbody>
                </table>
              </div>
            )}
          </Card>

          <Card
            title="Payouts"
            action={
              <div className="filter-row">
                <Select
                  value={payoutFilter}
                  aria-label="Filter payouts by status"
                  onChange={(e) => void changePayoutFilter(e.target.value)}
                >
                  {payoutFilters.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </Select>
              </div>
            }
          >
            {payouts.length === 0 ? (
              <Empty
                title="No payouts found"
                message={
                  payoutFilter
                    ? 'Try a different payout status filter.'
                    : 'Beneficiary payouts appear here when salary splits run.'
                }
              />
            ) : (
              <div className="table-wrap scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Payout</th>
                      <th>Customer</th>
                      <th>Destination</th>
                      <th>Status</th>
                      <th className="right">Amount</th>
                    </tr>
                  </thead>
                  <tbody>
                    {payouts.map((payout) => (
                      <tr key={payout.id}>
                        <td data-label="Payout">
                          <div className="mono small break">{payout.reference}</div>
                          <div className="muted tiny">{formatDateTime(payout.created_at)}</div>
                        </td>
                        <td data-label="Customer">
                          <div>{payout.user_name || payout.user_id.slice(0, 8)}</div>
                          <div className="muted tiny break">{payout.user_email}</div>
                        </td>
                        <td data-label="Destination">
                          <div>{payout.account_name || 'Beneficiary'}</div>
                          <div className="muted tiny">{payout.bank_code} · {payout.account_number}</div>
                        </td>
                        <td data-label="Status">
                          <StatusBadge status={payout.status} />
                          {payout.attempts > 0 ? (
                            <div className="muted tiny">Attempts: {payout.attempts}</div>
                          ) : null}
                          {payout.failure_reason ? (
                            <div className="muted tiny break">{payout.failure_reason}</div>
                          ) : null}
                        </td>
                        <td data-label="Amount" className="right strong">{koboToNaira(payout.amount_kobo)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>

          <Card title="Split runs">
            {runs.length === 0 ? (
              <Empty title="No split runs yet" message="Salary and manual split runs appear here." />
            ) : (
              <div className="table-wrap scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Run</th>
                      <th>Customer</th>
                      <th>Source</th>
                      <th>Status</th>
                      <th className="right">Salary</th>
                      <th className="right">Allocated</th>
                      <th />
                    </tr>
                  </thead>
                  <tbody>
                    {runs.map((run) => (
                      <tr key={run.id}>
                        <td data-label="Run">
                          <div className="mono small break">{run.id.slice(0, 8)}</div>
                          <div className="muted tiny">{formatDateTime(run.created_at)}</div>
                          {run.provider_ref ? (
                            <div className="muted tiny break">Ref: {run.provider_ref}</div>
                          ) : null}
                        </td>
                        <td data-label="Customer">
                          <div>{run.user_name || run.user_id.slice(0, 8)}</div>
                          <div className="muted tiny break">{run.user_email}</div>
                        </td>
                        <td data-label="Source">
                          <span>{titleCase(run.source)}</span>
                          {run.admin_email ? (
                            <div className="muted tiny break">Admin: {run.admin_email}</div>
                          ) : null}
                        </td>
                        <td data-label="Status"><StatusBadge status={run.status} /></td>
                        <td data-label="Salary" className="right">{koboToNaira(run.total_kobo)}</td>
                        <td data-label="Allocated" className="right strong">
                          {koboToNaira(run.allocated_kobo)}
                          <div className="muted tiny">Left {koboToNaira(run.remainder_kobo)}</div>
                        </td>
                        <td data-label="Actions" className="right">
                          <button
                            type="button"
                            className="text-link admin-link-btn"
                            onClick={() => void toggleRun(run.id)}
                            disabled={runLoading && runDetailId !== run.id}
                          >
                            {runDetailId === run.id ? 'Hide' : 'View'}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
            {runDetailId && runDetail && runs.some((run) => run.id === runDetailId) ? (
              <div className="admin-allocations">
                {runDetail.allocations.length === 0 ? (
                  <span className="muted small">No allocations.</span>
                ) : (
                  runDetail.allocations.map((allocation) => (
                    <div className="admin-allocation" key={allocation.id}>
                      <div>
                        <strong>{allocation.name || '—'}</strong>
                        <span>
                          {titleCase(allocation.destination)} · {koboToNaira(allocation.amount_kobo)} of{' '}
                          {koboToNaira(allocation.requested_kobo)}
                        </span>
                        {allocation.skip_reason ? <em>{titleCase(allocation.skip_reason)}</em> : null}
                      </div>
                      <StatusBadge status={allocation.status} />
                    </div>
                  ))
                )}
              </div>
            ) : null}
          </Card>

          <Card
            title="Platform transactions"
            action={
              <form className="filter-row" onSubmit={searchAdminTransactions}>
                <Input
                  placeholder="Search reference, customer or memo"
                  value={txQuery}
                  onChange={(e) => setTxQuery(e.target.value)}
                />
                <Button type="submit" variant="secondary">
                  Search
                </Button>
              </form>
            }
          >
            {adminTxns.length === 0 ? (
              <Empty title="No transactions found" message="Try a different search." />
            ) : (
              <div className="table-wrap scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Transaction</th>
                      <th>Customer</th>
                      <th>Status</th>
                      <th className="right">Amount</th>
                      <th className="right">Date</th>
                    </tr>
                  </thead>
                  <tbody>
                    {adminTxns.map((tx) => (
                      <tr key={tx.id}>
                        <td data-label="Transaction">
                          <div><strong>{titleCase(tx.type)}</strong></div>
                          <div className="muted tiny break">{tx.memo || '—'}</div>
                          <div className="mono tiny break">{tx.reference}</div>
                          {tx.provider_ref ? (
                            <div className="muted tiny break">Provider ref: {tx.provider_ref}</div>
                          ) : null}
                        </td>
                        <td data-label="Customer">
                          <div>{tx.user_name || '—'}</div>
                          <div className="muted tiny break">{tx.user_email}</div>
                        </td>
                        <td data-label="Status">
                          <StatusBadge status={tx.status} />
                          {tx.fee_kobo ? (
                            <div className="muted tiny">Fee {koboToNaira(tx.fee_kobo)}</div>
                          ) : null}
                        </td>
                        <td data-label="Amount" className="right strong">{koboToNaira(tx.amount_kobo)}</td>
                        <td data-label="Date" className="right muted">{formatDateTime(tx.created_at)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>

        <div className="stack gap">
          {selected ? (
            <Card
              title={selected.user.full_name || selected.user.email}
              action={<StatusBadge status={selected.user.kyc_status} />}
            >
              {detailLoading ? <Loading label="Loading customer…" /> : null}
              <div className="detail-list">
                <div><span className="muted">Email</span><span className="break">{selected.user.email}</span></div>
                <div><span className="muted">Phone</span><span>{selected.user.phone || '—'}</span></div>
                <div><span className="muted">Country</span><span>{selected.user.country || '—'}</span></div>
                <div><span className="muted">Employer</span><span>{selected.user.employer || '—'}</span></div>
                <div>
                  <span className="muted">Monthly salary</span>
                  <span>{selected.user.monthly_salary_kobo ? koboToNaira(selected.user.monthly_salary_kobo) : '—'}</span>
                </div>
                <div>
                  <span className="muted">Expected payday</span>
                  <span>{selected.user.expected_salary_day ? `Day ${selected.user.expected_salary_day}` : '—'}</span>
                </div>
                <div>
                  <span className="muted">Email verified</span>
                  <StatusBadge status={selected.user.email_verified ? 'verified' : 'pending'} />
                </div>
                <div>
                  <span className="muted">Salary account</span>
                  <StatusBadge status={selected.virtual_account?.status ?? 'none'} />
                </div>
                <div><span className="muted">Joined</span><span>{formatDate(selected.user.created_at)}</span></div>
              </div>

              {selected.virtual_account ? (
                <div className="account-box">
                  <span className="muted small">Salary account</span>
                  <strong className="account-number small">{selected.virtual_account.account_number}</strong>
                  <span className="muted small">
                    {selected.virtual_account.bank_name} · {selected.virtual_account.account_name}
                  </span>
                </div>
              ) : (
                <p className="muted small admin-gap-top">No salary account has been provisioned.</p>
              )}

              {sandboxEnabled ? (
                <div className="admin-actions">
                  <Button
                    onClick={approveKYC}
                    loading={busy === 'kyc'}
                    variant="secondary"
                    disabled={selected.user.kyc_status === 'approved'}
                  >
                    Approve KYC
                  </Button>
                </div>
              ) : null}

              <div className="divider" />
              <div className="stack">
                <h4 className="admin-section-title admin-no-margin">Salary pay-in</h4>
                <p className="muted small">
                  Create a Paystack checkout for this customer. Once paid, their active split rules run automatically.
                </p>
                {selectedEligibility && !selectedEligibility.ok ? (
                  <div className="admin-ineligible">
                    Pay-in unavailable: {selectedEligibility.reason}.
                  </div>
                ) : null}
                <Field label="Amount (₦)">
                  <Input
                    inputMode="decimal"
                    value={payinAmount}
                    disabled={!selectedEligibility?.ok}
                    onChange={(e) => {
                      setPayinAmount(e.target.value)
                      payinKeyRef.current = ''
                    }}
                    placeholder="250,000"
                  />
                </Field>
                <Button
                  onClick={() => void createPayin()}
                  loading={busy === 'payin'}
                  disabled={!selectedEligibility?.ok || payinAmountKobo <= 0}
                >
                  Create pay-in
                </Button>
                {selectedEligibility?.ok ? null : (
                  <p className="muted small">
                    A pay-in needs a verified email, approved KYC and an active salary account.
                  </p>
                )}
                {payinCreated ? (
                  <div className="created-payin">
                    <div>
                      <span className="muted small">New pay-in</span>
                      <strong>{koboToNaira(payinCreated.payin.amount_kobo)}</strong>
                      <div className="mono tiny break">{payinCreated.payin.reference}</div>
                    </div>
                    <div className="row gap end admin-created-actions">
                      {payinCreated.checkoutUrl ? (
                        <a
                          href={payinCreated.checkoutUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="btn btn-secondary"
                        >
                          Open checkout
                        </a>
                      ) : null}
                      {sandboxEnabled ? (
                        <Button
                          onClick={() => void simulatePayin(payinCreated.payin.id)}
                          loading={busy === payinCreated.payin.id}
                          disabled={busy !== '' && busy !== payinCreated.payin.id}
                        >
                          Simulate paid
                        </Button>
                      ) : null}
                    </div>
                    {!payinCreated.checkoutUrl && !sandboxEnabled ? (
                      <span className="muted tiny">
                        No checkout link is available. Enable live Paystack transfers or sandbox tools to finish it.
                      </span>
                    ) : null}
                  </div>
                ) : null}
              </div>

              <div className="divider" />
              <div className="mini-stats">
                <div><span className="muted">Wallets</span><strong>{selected.wallets.length}</strong></div>
                <div><span className="muted">Rules</span><strong>{selected.split_rules.length}</strong></div>
                <div><span className="muted">Runs</span><strong>{selected.split_runs.length}</strong></div>
                <div><span className="muted">Beneficiaries</span><strong>{selected.beneficiaries.length}</strong></div>
              </div>

              <h4 className="admin-section-title">KYC records</h4>
              {selected.kyc_records.length === 0 ? (
                <p className="muted small">No KYC records yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.kyc_records.map((record, index) => (
                    <div className="admin-item" key={`${recordText(record, 'provider')}-${index}`}>
                      <div className="admin-item-top">
                        <strong>
                          {titleCase(recordText(record, 'provider'))} · {titleCase(recordText(record, 'id_type'))} ••••
                          {recordText(record, 'id_last4')}
                        </strong>
                        <StatusBadge status={recordText(record, 'status')} />
                      </div>
                      <span>Checked {formatDate(recordText(record, 'created_at'))}</span>
                    </div>
                  ))}
                </div>
              )}

              <h4 className="admin-section-title">Salary payments</h4>
              {selected.salary_payments.length === 0 ? (
                <p className="muted small">No salary payments yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.salary_payments.map((payment) => (
                    <div className="admin-item" key={payment.id}>
                      <div className="admin-item-top">
                        <strong>{koboToNaira(payment.amount_kobo)}</strong>
                        <StatusBadge status={payment.status} />
                      </div>
                      <span>
                        {payment.sender_name || 'Salary credit'} · {formatDate(payment.received_at)}
                      </span>
                      <em className="mono break">{payment.provider_ref}</em>
                    </div>
                  ))}
                </div>
              )}

              <h4 className="admin-section-title">Wallets</h4>
              {selected.wallets.length === 0 ? (
                <p className="muted small">No wallets yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.wallets.map((wallet) => (
                    <div className="admin-item" key={wallet.id}>
                      <div className="admin-item-top">
                        <strong>{wallet.name}</strong>
                        <Badge tone="neutral">{titleCase(wallet.category)}</Badge>
                      </div>
                      <span>
                        Balance {koboToNaira(wallet.balance_kobo)}
                        {wallet.target_amount_kobo > 0
                          ? ` · Target ${koboToNaira(wallet.target_amount_kobo)}`
                          : ''}
                      </span>
                      {wallet.linked_split_rule_name ? (
                        <em>Linked rule: {wallet.linked_split_rule_name}</em>
                      ) : null}
                    </div>
                  ))}
                </div>
              )}

              <h4 className="admin-section-title">Beneficiaries</h4>
              {selected.beneficiaries.length === 0 ? (
                <p className="muted small">No beneficiaries yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.beneficiaries.map((beneficiary) => (
                    <div className="admin-item" key={beneficiary.id}>
                      <div className="admin-item-top">
                        <strong>{beneficiary.name}</strong>
                        <Badge tone="neutral">{titleCase(beneficiary.category)}</Badge>
                      </div>
                      <span>
                        {beneficiary.bank_name} · {beneficiary.account_number}
                      </span>
                      <em>{beneficiary.account_name}</em>
                    </div>
                  ))}
                </div>
              )}

              <h4 className="admin-section-title">Split rules</h4>
              {selected.split_rules.length === 0 ? (
                <p className="muted small">No split rules yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.split_rules.map((rule) => (
                    <div className="admin-item" key={rule.id}>
                      <div className="admin-item-top">
                        <strong>
                          #{rule.priority} · {rule.name}
                        </strong>
                        <StatusBadge status={rule.status} />
                      </div>
                      <span>
                        {titleCase(rule.destination)} · {allocationLabel(rule)}
                      </span>
                      {rule.bank_name || rule.account_number || rule.account_name ? (
                        <em>
                          {[rule.bank_name, rule.account_name, rule.account_number].filter(Boolean).join(' · ')}
                        </em>
                      ) : null}
                    </div>
                  ))}
                </div>
              )}

              <h4 className="admin-section-title">Split runs</h4>
              {selected.split_runs.length === 0 ? (
                <p className="muted small">No split runs yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.split_runs.map((run) => (
                    <div className="admin-item" key={run.id}>
                      <div className="admin-item-top">
                        <strong>{formatDateTime(run.created_at)}</strong>
                        <StatusBadge status={run.status} />
                      </div>
                      <span>
                        Salary {koboToNaira(run.total_kobo)} · Allocated {koboToNaira(run.allocated_kobo)} · Left{' '}
                        {koboToNaira(run.remainder_kobo)}
                      </span>
                      {run.wallet_kobo != null || run.transfers_kobo != null ? (
                        <span>
                          Wallets {koboToNaira(run.wallet_kobo ?? 0)} · Beneficiaries{' '}
                          {koboToNaira(run.transfers_kobo ?? 0)}
                        </span>
                      ) : null}
                      {run.provider_ref || run.source ? (
                        <em>
                          {[run.source ? `Source: ${titleCase(run.source)}` : '', run.provider_ref].filter(Boolean).join(' · ')}
                        </em>
                      ) : null}
                      <button
                        type="button"
                        className="text-link admin-link-btn"
                        onClick={() => void toggleRun(run.id)}
                        disabled={runLoading && runDetailId !== run.id}
                      >
                        {runDetailId === run.id ? 'Hide allocations' : 'View allocations'}
                      </button>
                      {runDetailId === run.id && runDetail ? (
                        <div className="admin-allocations">
                          {runDetail.allocations.length === 0 ? (
                            <span className="muted small">No allocations.</span>
                          ) : (
                            runDetail.allocations.map((allocation) => (
                              <div className="admin-allocation" key={allocation.id}>
                                <div>
                                  <strong>{allocation.name || '—'}</strong>
                                  <span>
                                    {titleCase(allocation.destination)} · {koboToNaira(allocation.amount_kobo)} of{' '}
                                    {koboToNaira(allocation.requested_kobo)}
                                  </span>
                                  {allocation.skip_reason ? (
                                    <em>{titleCase(allocation.skip_reason)}</em>
                                  ) : null}
                                </div>
                                <StatusBadge status={allocation.status} />
                              </div>
                            ))
                          )}
                        </div>
                      ) : null}
                    </div>
                  ))}
                </div>
              )}

              <h4 className="admin-section-title">Recent transactions</h4>
              {!selected.transactions || selected.transactions.length === 0 ? (
                <p className="muted small">No transactions yet.</p>
              ) : (
                <div className="admin-list">
                  {selected.transactions.map((tx) => (
                    <div className="admin-item" key={tx.id}>
                      <div className="admin-item-top">
                        <strong>{titleCase(tx.type)} · {koboToNaira(tx.amount_kobo)}</strong>
                        <StatusBadge status={tx.status} />
                      </div>
                      <span>{tx.memo || tx.reference || '—'}</span>
                      {tx.provider_ref ? <em>Provider ref: {tx.provider_ref}</em> : null}
                      <em>{formatDate(tx.created_at)} · Fee {koboToNaira(tx.fee_kobo ?? 0)}</em>
                    </div>
                  ))}
                </div>
              )}

              <div className="admin-detail-actions">
                <Button variant="ghost" onClick={() => setSelected(null)}>
                  Close customer
                </Button>
              </div>
            </Card>
          ) : (
            <Card title="Customer lookup">
              <Empty
                title="Select a customer"
                message="Open a row to inspect profile, verification, salary account, pay-ins, rules and split runs."
              />
            </Card>
          )}

          <Card title="API status">
            <div className="detail-list">
              <div><span className="muted">Eligible customers</span><strong>{eligibleUsers.length}</strong></div>
              <div><span className="muted">Pay-ins tracked</span><strong>{payins.length}</strong></div>
              <div>
                <span className="muted">Payouts tracked</span>
                <strong>{reconciliation?.total_transfers ?? payouts.length}</strong>
              </div>
              <div>
                <span className="muted">Pending payouts</span>
                <strong>{pendingPayouts ?? '—'}</strong>
              </div>
              <div>
                <span className="muted">Failed payouts</span>
                <strong>{reconciliation?.failed_transfers ?? '—'}</strong>
              </div>
              <div>
                <span className="muted">Ledger</span>
                {reconciliation ? (
                  <Badge tone={reconciliation.ledger_balanced ? 'success' : 'danger'}>
                    {reconciliation.ledger_balanced ? 'Balanced' : 'Out of balance'}
                  </Badge>
                ) : (
                  <span className="muted">—</span>
                )}
              </div>
              <div>
                <span className="muted">Sandbox tools</span>
                <Badge tone={sandboxEnabled ? 'warning' : 'neutral'}>{sandboxEnabled ? 'On' : 'Off'}</Badge>
              </div>
              <div><span className="muted">Last refresh</span><span>{lastLoaded ? formatDateTime(lastLoaded) : '—'}</span></div>
            </div>
            <p className="muted small">
              {sandboxEnabled
                ? 'Sandbox tools are enabled on the API. Use them only for testing.'
                : 'Sandbox tools are off on this API. Use the Paystack checkout link to complete each pay-in.'}
            </p>
            <div className="admin-actions">
              <Button
                variant="secondary"
                onClick={() => void repairRuns()}
                loading={busy === 'repair'}
                disabled={busy !== '' && busy !== 'repair'}
              >
                Repair run statuses
              </Button>
            </div>
          </Card>
        </div>
      </div>
    </>
  )
}
