import { useEffect, useMemo, useState } from 'react'
import { ApiError, api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type { AdminOverview, AdminUserDetail, AdminUserListItem, PayinIntent } from '../types'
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
  const [query, setQuery] = useState('')
  const [kycFilter, setKycFilter] = useState('')
  const [selected, setSelected] = useState<AdminUserDetail | null>(null)
  const [loading, setLoading] = useState(true)
  const [detailLoading, setDetailLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [payinAmount, setPayinAmount] = useState('')
  const [payinCreated, setPayinCreated] = useState<PayinIntent | null>(null)
  const [payinCheckoutUrl, setPayinCheckoutUrl] = useState('')
  const [sandboxEnabled, setSandboxEnabled] = useState(false)
  const [lastLoaded, setLastLoaded] = useState('')

  async function load() {
    try {
      const [ovRes, usersRes, payinRes, statusRes] = await Promise.all([
        api.adminOverview(),
        api.adminUsers({ limit: 100 }),
        api.adminPayins(),
        api.systemStatus().catch(() => null),
      ])
      setOverview(ovRes.overview)
      setUsers(usersRes.users)
      setPayins(payinRes.payins)
      setSandboxEnabled(Boolean(statusRes?.sandbox_tools_enabled))
      setLastLoaded(new Date().toISOString())
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the admin console.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [])

  useLiveEvent(() => {
    void load()
    if (selected) {
      void api
        .adminUser(selected.user.id)
        .then((res) => setSelected(res.user))
        .catch(() => undefined)
    }
  }, 'admin.updated')

  async function searchUsers(event?: React.FormEvent) {
    event?.preventDefault()
    setError('')
    try {
      const res = await api.adminUsers({ q: query.trim(), kyc_status: kycFilter, limit: 100 })
      setUsers(res.users)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not search customers.')
    }
  }

  async function openUser(item: AdminUserListItem) {
    setError('')
    setNotice('')
    setPayinCreated(null)
    setPayinCheckoutUrl('')
    setPayinAmount('')
    setDetailLoading(true)
    try {
      const res = await api.adminUser(item.user.id)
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
      await openUser({ user: res.user, va_status: '', payin_eligible: false, ineligible_reason: '' })
      setNotice(res.status === 'already_approved' ? 'Customer is already approved.' : 'KYC approved.')
      await load()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'sandbox_disabled') setSandboxEnabled(false)
      setError(err instanceof Error ? err.message : 'Could not approve KYC.')
    } finally {
      setBusy('')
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
      const res = await api.adminCreatePayin(selected.user.id, amount, crypto.randomUUID())
      const checkoutUrl = res.checkout_url || res.payin.checkout_url || ''
      setPayinCreated(res.payin)
      setPayinCheckoutUrl(checkoutUrl)
      setNotice(
        checkoutUrl
          ? 'Pay-in created. Open the checkout to complete payment.'
          : 'Pay-in created.',
      )
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the pay-in.')
    } finally {
      setBusy('')
    }
  }

  async function simulatePayin(id: string) {
    if (!window.confirm('Simulate a successful Paystack payment for this pay-in? This will credit salary.')) return
    setError('')
    setNotice('')
    setBusy(id)
    try {
      await api.adminSimulatePayin(id)
      await load()
      if (selected) await openUser({ user: selected.user, va_status: '', payin_eligible: false, ineligible_reason: '' })
      setNotice('Pay-in marked paid and salary credited.')
    } catch (err) {
      if (err instanceof ApiError && err.code === 'sandbox_disabled') setSandboxEnabled(false)
      setError(err instanceof Error ? err.message : 'Could not simulate the pay-in.')
    } finally {
      setBusy('')
    }
  }

  const filtered = useMemo(
    () => users.filter((item) => !kycFilter || item.user.kyc_status === kycFilter),
    [users, kycFilter],
  )

  if (loading) return <Loading label="Loading admin console…" />

  const eligibleUsers = users.filter((item) => item.payin_eligible)

  return (
    <>
      <PageHeader
        eyebrow="Admin"
        title="Operations console"
        description="Customers, pay-ins and split health."
        action={
          <Button variant="secondary" onClick={load}>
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
                    setKycFilter(e.target.value)
                    void api
                      .adminUsers({ q: query.trim(), kyc_status: e.target.value, limit: 100 })
                      .then((res) => setUsers(res.users))
                      .catch(() => undefined)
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
                      <tr key={item.user.id} className="clickable" onClick={() => openUser(item)}>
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
                            <span className="muted small">{titleCase(item.ineligible_reason || 'No')}</span>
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
                      return (
                        <tr key={payin.id}>
                          <td data-label="Reference" className="mono small">{payin.reference || payin.id.slice(0, 8)}</td>
                          <td data-label="Customer">
                            <div>{user?.full_name || payin.user_id.slice(0, 8)}</div>
                            <div className="muted tiny">{user?.email}</div>
                          </td>
                          <td data-label="Status"><StatusBadge status={payin.status} /></td>
                          <td data-label="Amount" className="right strong">{koboToNaira(payin.amount_kobo)}</td>
                          <td data-label="Created" className="right muted">{formatDate(payin.created_at)}</td>
                          <td data-label="Actions" className="right">
                            {payin.status !== 'paid' ? (
                              <div className="row gap end">
                                {checkoutUrl ? (
                                  <a
                                    href={checkoutUrl}
                                    target="_blank"
                                    rel="noreferrer"
                                    className="btn btn-ghost"
                                  >
                                    Open checkout
                                  </a>
                                ) : null}
                                {sandboxEnabled ? (
                                  <Button
                                    variant="ghost"
                                    onClick={() => simulatePayin(payin.id)}
                                    loading={busy === payin.id}
                                  >
                                    Simulate
                                  </Button>
                                ) : null}
                              </div>
                            ) : null}
                          </td>
                        </tr>
                      )
                    })}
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
                <div><span className="muted">Email verified</span><StatusBadge status={selected.user.email_verified ? 'verified' : 'pending'} /></div>
                <div><span className="muted">Salary account</span><StatusBadge status={selected.virtual_account?.status ?? 'none'} /></div>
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
              ) : null}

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
                <h4>Pay-in</h4>
                <p className="muted small">
                  Create a Paystack checkout for this customer.
                  {sandboxEnabled ? ' You can also simulate payment to credit salary.' : ''}
                </p>
                <Field label="Amount (₦)">
                  <Input
                    inputMode="decimal"
                    value={payinAmount}
                    onChange={(e) => setPayinAmount(e.target.value)}
                    placeholder="250,000"
                  />
                </Field>
                <Button onClick={createPayin} loading={busy === 'payin'} disabled={!selected.user.email_verified}>
                  Create pay-in
                </Button>
                {!selected.user.email_verified ? (
                  <p className="muted small">Customer email must be verified before a pay-in.</p>
                ) : null}
                {payinCreated ? (
                  <div className="created-payin">
                    <div>
                      <span className="muted small">New pay-in</span>
                      <strong>{koboToNaira(payinCreated.amount_kobo)}</strong>
                      <div className="mono tiny break">{payinCreated.reference}</div>
                    </div>
                    <div className="row gap end">
                      {payinCheckoutUrl ? (
                        <a href={payinCheckoutUrl} target="_blank" rel="noreferrer" className="btn btn-secondary">
                          Open checkout
                        </a>
                      ) : null}
                      {sandboxEnabled ? (
                        <Button
                          onClick={() => simulatePayin(payinCreated.id)}
                          loading={busy === payinCreated.id}
                        >
                          Simulate paid
                        </Button>
                      ) : null}
                    </div>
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

              <Button variant="ghost" onClick={() => setSelected(null)}>
                Close customer
              </Button>
            </Card>
          ) : (
            <Card title="Customer lookup">
              <Empty title="Select a customer" message="Open a row to inspect KYC, salary account and split setup." />
            </Card>
          )}

          <Card title="API status">
            <div className="detail-list">
              <div><span className="muted">Eligible customers</span><strong>{eligibleUsers.length}</strong></div>
              <div><span className="muted">Pay-ins tracked</span><strong>{payins.length}</strong></div>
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
          </Card>
        </div>
      </div>
    </>
  )
}
