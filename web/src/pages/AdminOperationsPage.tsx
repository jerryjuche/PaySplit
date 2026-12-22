import { useEffect, useState } from 'react'
import { ApiError, api } from '../api'
import { useLiveEvent } from '../live'
import type {
  AdminRunSummary,
  AdminTransaction,
  AdminTransfer,
  PayinIntent,
  ReconciliationSummary,
  SplitRun,
} from '../types'
import { formatDateTime, koboToNaira, titleCase } from '../ui'
import {
  AdminBreadcrumb,
  FilterTabs,
  Pill,
  SearchBox,
  dateTimeRows,
  shortId,
  txStatusLabel,
} from '../components/adminUi'
import { IconEye } from '../components/AdminIcons'

const payoutFilters = [
  { key: '', label: 'All statuses' },
  { key: 'pending', label: 'Pending' },
  { key: 'processing', label: 'Processing' },
  { key: 'succeeded', label: 'Succeeded' },
  { key: 'failed', label: 'Failed' },
  { key: 'reversed', label: 'Reversed' },
]

export function AdminOperationsPage() {
  const [payins, setPayins] = useState<PayinIntent[]>([])
  const [payouts, setPayouts] = useState<AdminTransfer[]>([])
  const [runs, setRuns] = useState<AdminRunSummary[]>([])
  const [adminTxns, setAdminTxns] = useState<AdminTransaction[]>([])
  const [reconciliation, setReconciliation] = useState<ReconciliationSummary | null>(null)
  const [sandboxEnabled, setSandboxEnabled] = useState(false)
  const [payoutFilter, setPayoutFilter] = useState('')
  const [txQuery, setTxQuery] = useState('')
  const [txQueryApplied, setTxQueryApplied] = useState('')
  const [runDetailId, setRunDetailId] = useState('')
  const [runDetail, setRunDetail] = useState<SplitRun | null>(null)
  const [runLoading, setRunLoading] = useState(false)
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [lastLoaded, setLastLoaded] = useState('')
  const [loading, setLoading] = useState(true)

  async function load(status = payoutFilter, q = txQueryApplied) {
    try {
      const [payinRes, payoutRes, runsRes, txRes, statusRes, reconRes] = await Promise.all([
        api.adminPayins(),
        api.adminPayouts({ status, limit: 100 }),
        api.adminRuns({ limit: 50 }),
        api.adminTransactions({ q: q.trim(), limit: 100 }),
        api.systemStatus().catch(() => null),
        api.adminReconciliation().catch(() => null),
      ])
      setPayins(payinRes.payins)
      setPayouts(payoutRes.payouts)
      setRuns(runsRes.runs)
      setAdminTxns(txRes.transactions)
      setReconciliation(reconRes?.reconciliation ?? null)
      setSandboxEnabled(Boolean(statusRes?.sandbox_tools_enabled))
      setLastLoaded(new Date().toISOString())
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load operations data.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent(() => {
    void load()
  }, 'admin.updated')

  async function simulatePayin(id: string) {
    if (!window.confirm('Simulate a successful Paystack payment for this pay-in? This will credit salary.')) return
    setError('')
    setNotice('')
    setBusy(id)
    try {
      await api.adminSimulatePayin(id)
      setNotice('Pay-in marked paid and salary credited.')
      await load()
    } catch (err) {
      if (err instanceof ApiError && err.code === 'sandbox_disabled') setSandboxEnabled(false)
      setError(err instanceof Error ? err.message : 'Could not simulate the pay-in.')
    } finally {
      setBusy('')
    }
  }

  async function changePayoutFilter(value: string) {
    setPayoutFilter(value)
    await load(value, txQueryApplied)
  }

  function searchTransactions(event: React.FormEvent) {
    event.preventDefault()
    setTxQueryApplied(txQuery)
    void load(payoutFilter, txQuery)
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

  const pendingPayouts = reconciliation ? reconciliation.pending_transfers + reconciliation.processing_transfers : null

  return (
    <div className="adm-page">
      <div className="adm-page-title">
        <h1>Operations</h1>
        <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/admin' }, { label: 'Operations' }]} />
      </div>

      {notice ? <div className="adm-alert success">{notice}</div> : null}
      {error ? <div className="adm-alert danger">{error}</div> : null}

      <div className="adm-ops-grid">
        <section className="adm-panel">
          <div className="adm-panel-head">
            <h2>API status</h2>
          </div>
          <div className="adm-detail-box">
            <div className="adm-kv-row">
              <span>Pay-ins tracked</span>
              <strong>{payins.length}</strong>
            </div>
            <div className="adm-kv-row">
              <span>Payouts tracked</span>
              <strong>{reconciliation?.total_transfers ?? payouts.length}</strong>
            </div>
            <div className="adm-kv-row">
              <span>Pending payouts</span>
              <strong>{pendingPayouts ?? '—'}</strong>
            </div>
            <div className="adm-kv-row">
              <span>Failed payouts</span>
              <strong>{reconciliation?.failed_transfers ?? '—'}</strong>
            </div>
            <div className="adm-kv-row">
              <span>Ledger</span>
              {reconciliation ? (
                <Pill tone={reconciliation.ledger_balanced ? 'success' : 'danger'}>
                  {reconciliation.ledger_balanced ? 'Balanced' : 'Out of balance'}
                </Pill>
              ) : (
                <span>—</span>
              )}
            </div>
            <div className="adm-kv-row">
              <span>Sandbox tools</span>
              <Pill tone={sandboxEnabled ? 'warning' : 'neutral'}>{sandboxEnabled ? 'On' : 'Off'}</Pill>
            </div>
            <div className="adm-kv-row">
              <span>Last refresh</span>
              <strong>{lastLoaded ? formatDateTime(lastLoaded) : '—'}</strong>
            </div>
          </div>
          <p className="adm-muted adm-ops-note">
            {sandboxEnabled
              ? 'Sandbox tools are enabled on the API. Use them only for testing.'
              : 'Sandbox tools are off on this API. Use the Paystack checkout link to complete each pay-in.'}
          </p>
          <button
            type="button"
            className="adm-btn secondary"
            onClick={() => void repairRuns()}
            disabled={busy !== ''}
          >
            {busy === 'repair' ? 'Repairing…' : 'Repair run statuses'}
          </button>
        </section>

        <section className="adm-panel">
          <div className="adm-panel-head">
            <h2>Pay-ins</h2>
          </div>
          {loading ? (
            <div className="adm-loading inline">
              <span className="adm-spinner" /> Loading…
            </div>
          ) : payins.length === 0 ? (
            <div className="adm-empty">No pay-ins yet. Create one from Manage Users.</div>
          ) : (
            <div className="adm-table-wrap">
              <table className="adm-table">
                <thead>
                  <tr>
                    <th>Reference</th>
                    <th>Customer</th>
                    <th>Status</th>
                    <th className="right">Amount</th>
                    <th className="right">Created</th>
                    <th className="right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {payins.map((payin) => {
                    const status = txStatusLabel(payin.status)
                    const checkoutUrl = payin.checkout_url || ''
                    const rowBusy = busy === payin.id
                    return (
                      <tr key={payin.id}>
                        <td data-label="" className="adm-mono" title={payin.reference || payin.id}>{shortId(payin.reference || payin.id, 14)}</td>
                        <td data-label="Customer">
                          <strong>{payin.user_name || payin.user_id.slice(0, 8)}</strong>
                          <div className="adm-sub">{payin.user_email}</div>
                        </td>
                        <td data-label="Status">
                          <Pill tone={status.tone}>{status.label}</Pill>
                        </td>
                        <td data-label="Amount" className="right adm-strong">{koboToNaira(payin.amount_kobo)}</td>
                        <td data-label="Created" className="right">{dateTimeRows(payin.created_at)}</td>
                        <td data-label="Actions" className="right">
                          {payin.status === 'paid' ? (
                            <span className="adm-muted">Completed</span>
                          ) : payin.status === 'failed' ? (
                            <span className="adm-muted">Not started</span>
                          ) : (
                            <div className="adm-row-actions">
                              {checkoutUrl ? (
                                <a href={checkoutUrl} target="_blank" rel="noreferrer" className="adm-link">
                                  Open checkout
                                </a>
                              ) : null}
                              {sandboxEnabled ? (
                                <button
                                  type="button"
                                  className="adm-btn secondary sm"
                                  disabled={busy !== '' && !rowBusy}
                                  onClick={() => void simulatePayin(payin.id)}
                                >
                                  {rowBusy ? 'Simulating…' : 'Simulate'}
                                </button>
                              ) : null}
                              {!checkoutUrl && !sandboxEnabled ? (
                                <span className="adm-muted">No checkout link</span>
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
        </section>
      </div>

      <section className="adm-panel">
        <div className="adm-panel-head">
          <h2>Payouts</h2>
          <FilterTabs tabs={payoutFilters.map((f) => ({ key: f.key, label: f.label }))} value={payoutFilter} onChange={(k) => void changePayoutFilter(k)} />
        </div>
        {payouts.length === 0 ? (
          <div className="adm-empty">
            {payoutFilter
              ? 'Try a different payout status filter.'
              : 'Beneficiary payouts appear here when salary splits run.'}
          </div>
        ) : (
          <div className="adm-table-wrap">
            <table className="adm-table">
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
                {payouts.map((payout) => {
                  const status = txStatusLabel(payout.status)
                  return (
                    <tr key={payout.id}>
                      <td data-label="">
                        <span className="adm-mono" title={payout.reference}>{shortId(payout.reference, 16)}</span>
                        <div className="adm-sub">{dateTimeRows(payout.created_at)}</div>
                      </td>
                      <td data-label="Customer">
                        <strong>{payout.user_name || payout.user_id.slice(0, 8)}</strong>
                        <div className="adm-sub">{payout.user_email}</div>
                      </td>
                      <td data-label="Destination">
                        <strong>{payout.account_name || 'Beneficiary'}</strong>
                        <div className="adm-sub">
                          {payout.bank_code} · {payout.account_number}
                        </div>
                      </td>
                      <td data-label="Status">
                        <Pill tone={status.tone}>{status.label}</Pill>
                        {payout.attempts > 0 ? <div className="adm-sub">Attempts: {payout.attempts}</div> : null}
                        {payout.failure_reason ? <div className="adm-sub danger">{payout.failure_reason}</div> : null}
                      </td>
                      <td data-label="Amount" className="right adm-strong">{koboToNaira(payout.amount_kobo)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <div className="adm-panel-foot">
          <span>Showing {payouts.length} payout{payouts.length === 1 ? '' : 's'}</span>
        </div>
      </section>

      <section className="adm-panel">
        <div className="adm-panel-head">
          <h2>Split runs</h2>
        </div>
        {runs.length === 0 ? (
          <div className="adm-empty">No split runs yet. Salary and manual split runs appear here.</div>
        ) : (
          <div className="adm-table-wrap">
            <table className="adm-table">
              <thead>
                <tr>
                  <th>Run</th>
                  <th>Customer</th>
                  <th>Source</th>
                  <th>Status</th>
                  <th className="right">Salary</th>
                  <th className="right">Allocated</th>
                  <th className="right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {runs.map((run) => {
                  const status = txStatusLabel(run.status)
                  const open = runDetailId === run.id
                  return (
                    <RunRows
                      key={run.id}
                      run={run}
                      status={status}
                      open={open}
                      detail={open ? runDetail : null}
                      loading={runLoading && runDetailId !== run.id}
                      onToggle={() => void toggleRun(run.id)}
                    />
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <div className="adm-panel-foot">
          <span>Showing {runs.length} split run{runs.length === 1 ? '' : 's'}</span>
        </div>
      </section>

      <section className="adm-panel">
        <div className="adm-panel-head">
          <h2>Platform transactions</h2>
          <form onSubmit={searchTransactions}>
            <SearchBox
              value={txQuery}
              onChange={setTxQuery}
              placeholder="Search reference, customer or memo"
            />
          </form>
        </div>
        {adminTxns.length === 0 ? (
          <div className="adm-empty">No transactions found. Try a different search.</div>
        ) : (
          <div className="adm-table-wrap">
            <table className="adm-table">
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
                {adminTxns.map((tx) => {
                  const status = txStatusLabel(tx.status)
                  return (
                    <tr key={tx.id}>
                      <td data-label="">
                        <strong>{titleCase(tx.type)}</strong>
                        <div className="adm-sub" title={tx.memo || ''}>{tx.memo ? shortId(tx.memo, 32) : '—'}</div>
                        <div className="adm-sub adm-mono" title={tx.reference}>{shortId(tx.reference, 16)}</div>
                        {tx.provider_ref ? <div className="adm-sub" title={tx.provider_ref}>Provider ref: {shortId(tx.provider_ref, 16)}</div> : null}
                      </td>
                      <td data-label="Customer">
                        <strong>{tx.user_name || '—'}</strong>
                        <div className="adm-sub">{tx.user_email}</div>
                      </td>
                      <td data-label="Status">
                        <Pill tone={status.tone}>{status.label}</Pill>
                        {tx.fee_kobo ? <div className="adm-sub">Fee {koboToNaira(tx.fee_kobo)}</div> : null}
                      </td>
                      <td data-label="Amount" className="right adm-strong">{koboToNaira(tx.amount_kobo)}</td>
                      <td data-label="Date" className="right">{dateTimeRows(tx.created_at)}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <div className="adm-panel-foot">
          <span>Showing {adminTxns.length} transaction{adminTxns.length === 1 ? '' : 's'}</span>
        </div>
      </section>
    </div>
  )
}

function RunRows({
  run,
  status,
  open,
  detail,
  loading,
  onToggle,
}: {
  run: AdminRunSummary
  status: { tone: string; label: string }
  open: boolean
  detail: SplitRun | null
  loading: boolean
  onToggle: () => void
}) {
  return (
    <>
      <tr>
        <td data-label="">
          <span className="adm-mono">{run.id.slice(0, 8)}</span>
          <div className="adm-sub">{dateTimeRows(run.created_at)}</div>
          {run.provider_ref ? <div className="adm-sub">Ref: {run.provider_ref}</div> : null}
        </td>
        <td data-label="Customer">
          <strong>{run.user_name || run.user_id.slice(0, 8)}</strong>
          <div className="adm-sub">{run.user_email}</div>
        </td>
        <td data-label="Source">
          {titleCase(run.source)}
          {run.admin_email ? <div className="adm-sub">Admin: {run.admin_email}</div> : null}
        </td>
        <td data-label="Status">
          <Pill tone={status.tone}>{status.label}</Pill>
        </td>
        <td data-label="Salary" className="right">{koboToNaira(run.total_kobo)}</td>
        <td data-label="Allocated" className="right adm-strong">
          {koboToNaira(run.allocated_kobo)}
          <div className="adm-sub">Left {koboToNaira(run.remainder_kobo)}</div>
        </td>
        <td data-label="Actions" className="right">
          <button type="button" className="adm-eye" aria-label={open ? 'Hide allocations' : 'View allocations'} onClick={onToggle} disabled={loading}>
            <IconEye size={18} />
          </button>
        </td>
      </tr>
      {open ? (
        <tr className="adm-detail-row">
          <td colSpan={7}>
            {detail ? (
              detail.allocations.length === 0 ? (
                <span className="adm-muted">No allocations.</span>
              ) : (
                <div className="adm-alloc-list">
                  {detail.allocations.map((allocation) => {
                    const aStatus = txStatusLabel(allocation.status)
                    return (
                      <div className="adm-alloc-row" key={allocation.id}>
                        <div>
                          <strong>{allocation.name || '—'}</strong>
                          <span>
                            {titleCase(allocation.destination)} · {koboToNaira(allocation.amount_kobo)} of{' '}
                            {koboToNaira(allocation.requested_kobo)}
                          </span>
                          {allocation.skip_reason ? <em>{titleCase(allocation.skip_reason)}</em> : null}
                        </div>
                        <Pill tone={aStatus.tone}>{aStatus.label}</Pill>
                      </div>
                    )
                  })}
                </div>
              )
            ) : (
              <span className="adm-muted">Loading allocations…</span>
            )}
          </td>
        </tr>
      ) : null}
    </>
  )
}
