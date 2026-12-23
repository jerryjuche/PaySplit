import { useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { Beneficiary, SplitRun, SplitRunSummary, Transaction, Wallet } from '../types'
import { koboToNaira, titleCase } from '../ui'
import {
  AdminBreadcrumb,
  FilterTabs,
  Pagination,
  Pill,
  SearchBox,
  dateTimeRows,
  txStatusLabel,
} from '../components/adminUi'
import { useAuth } from '../auth'
import {
  IconArrowDownLeft,
  IconChevronRight,
  IconClose,
  IconDownload,
  IconReceipt,
  IconSearch,
  IconSend,
  IconWallet,
} from '../components/AdminIcons'

type DownloadKey = 'csv' | 'receipt' | null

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

type Row = {
  tx: Transaction
  reference: string
  destination: string
  destinationType: 'Wallet' | 'Beneficiary' | 'Salary' | 'Other'
  category: string
  income: boolean
  tone: 'blue' | 'orange' | 'green' | 'neutral'
}

function buildRows(
  transactions: Transaction[],
  wallets: Wallet[],
  beneficiaries: Beneficiary[],
  salarySender: string,
): Row[] {
  const walletMap = new Map(wallets.map((w) => [w.id, w]))
  const benMap = new Map(beneficiaries.map((b) => [b.id, b]))
  return transactions.map((tx) => {
    const income = tx.type === 'salary' || tx.type === 'wallet_to_salary'
    const wallet = tx.wallet_id ? walletMap.get(tx.wallet_id) : undefined
    const beneficiary = tx.beneficiary_id ? benMap.get(tx.beneficiary_id) : undefined
    let destination = tx.memo || titleCase(tx.type)
    let category = titleCase(tx.type)
    let destinationType: Row['destinationType'] = 'Other'
    let tone: Row['tone'] = 'neutral'
    if (wallet) {
      destination = tx.type === 'wallet_to_salary' ? `${wallet.name} Wallet` : `${wallet.name} Wallet`
      category = titleCase(wallet.category)
      destinationType = 'Wallet'
      tone = 'blue'
    } else if (beneficiary) {
      destination = `Transfer to ${beneficiary.name}`
      category = titleCase(beneficiary.category)
      destinationType = 'Beneficiary'
      tone = 'orange'
    } else if (income) {
      destination = tx.type === 'salary' ? `Transfer from ${salarySender}` : tx.memo || 'Transfer from wallet'
      category = 'Salary'
      destinationType = 'Salary'
      tone = 'green'
    } else if (tx.type === 'transfer' || tx.type === 'bills') {
      destination = tx.memo || 'Transfer to Beneficiary'
      category = 'Transfer'
      destinationType = 'Beneficiary'
      tone = 'orange'
    }
    return {
      tx,
      reference: tx.reference || tx.id.slice(0, 8),
      destination,
      destinationType,
      category,
      income,
      tone,
    }
  })
}

function RowIcon({ row, size = 16 }: { row: Row; size?: number }) {
  if (row.income) return <IconArrowDownLeft size={size} />
  if (row.destinationType === 'Wallet') return <IconWallet size={size} />
  if (row.destinationType === 'Beneficiary') return <IconSend size={size} />
  return <IconReceipt size={size} />
}

function formatTimestamp(value: string) {
  const d = new Date(value)
  if (Number.isNaN(d.getTime())) return value
  const date = d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
  const time = d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit' })
  return `${date} at ${time}`
}

export function ActivityPage() {
  const [params, setParams] = useSearchParams()
  const [transactions, setTransactions] = useState<Transaction[]>([])
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([])
  const [runs, setRuns] = useState<SplitRunSummary[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [actionError, setActionError] = useState('')
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const [page, setPage] = useState(1)
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [selectedTx, setSelectedTx] = useState<Transaction | null>(null)
  const [selectedRun, setSelectedRun] = useState<SplitRun | null>(null)
  const [downloading, setDownloading] = useState<DownloadKey>(null)
  const [exporting, setExporting] = useState(false)
  const [receiptView, setReceiptView] = useState(false)
  const { user } = useAuth()

  async function refresh() {
    try {
      const [txRes, walletRes, benRes, runsRes] = await Promise.all([
        api.transactions({ limit: 100 }),
        api.wallets().catch(() => ({ wallets: [] as Wallet[] })),
        api.beneficiaries().catch(() => ({ beneficiaries: [] as Beneficiary[] })),
        api.splitHistory().catch(() => ({ runs: [] as SplitRunSummary[] })),
      ])
      setTransactions(txRes.transactions)
      setWallets(walletRes.wallets)
      setBeneficiaries(benRes.beneficiaries)
      setRuns(runsRes.runs)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load transactions.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent(() => {
    void refresh()
  }, 'money.updated')

  const txIdFromUrl = params.get('tx')
  useEffect(() => {
    if (!txIdFromUrl) return
    const found = transactions.find((tx) => tx.id === txIdFromUrl || tx.reference === txIdFromUrl)
    if (found) {
      setSelectedTx(found)
      return
    }
    api
      .transaction(txIdFromUrl)
      .then((res) => setSelectedTx(res.transaction))
      .catch(() => undefined)
  }, [txIdFromUrl, transactions])

  const rows = useMemo(() => {
    const sender = beneficiaries[0]?.account_name ? 'Employer' : 'Employer'
    return buildRows(transactions, wallets, beneficiaries, sender)
  }, [transactions, wallets, beneficiaries])

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return rows.filter((row) => {
      if (filter === 'wallet' && row.destinationType !== 'Wallet') return false
      if (filter === 'beneficiary' && row.destinationType !== 'Beneficiary') return false
      if (!q) return true
      return [row.reference, row.destination, row.category, txStatusLabel(row.tx.status).label]
        .join(' ')
        .toLowerCase()
        .includes(q)
    })
  }, [rows, search, filter])

  useEffect(() => {
    setPage(1)
  }, [search, filter])

  const PAGE = 10
  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE))
  const safePage = Math.min(page, pageCount)
  const visible = filtered.slice((safePage - 1) * PAGE, safePage * PAGE)

  function toggleRow(id: string) {
    setSelected((current) => {
      const next = new Set(current)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  }

  function toggleAll() {
    setSelected((current) => {
      const allSelected = visible.length > 0 && visible.every((row) => current.has(row.tx.id))
      const next = new Set(current)
      if (allSelected) visible.forEach((row) => next.delete(row.tx.id))
      else visible.forEach((row) => next.add(row.tx.id))
      return next
    })
  }

  function openTx(row: Row) {
    setActionError('')
    setReceiptView(false)
    setSelectedTx(row.tx)
    const next = new URLSearchParams(params)
    next.set('tx', row.tx.id)
    setParams(next, { replace: true })
  }

  function closeTx() {
    setSelectedTx(null)
    setReceiptView(false)
    setActionError('')
    const next = new URLSearchParams(params)
    next.delete('tx')
    next.delete('run')
    setParams(next, { replace: true })
  }

  async function openRun(run: SplitRunSummary) {
    setActionError('')
    try {
      const res = await api.splitRun(run.id)
      setSelectedRun(res.run)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the split run.')
    }
  }

  async function exportStatement() {
    setError('')
    setExporting(true)
    try {
      const blob = await api.exportStatement('pdf')
      triggerDownload(blob, `paysplit-statement-${new Date().toISOString().slice(0, 10)}.pdf`)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not export the statement.')
    } finally {
      setExporting(false)
    }
  }

  async function downloadReceipt(tx: Transaction) {
    setActionError('')
    setDownloading('receipt')
    try {
      const blob = await api.receipt(tx.id)
      triggerDownload(blob, `paysplit-receipt-${tx.id.slice(0, 8)}.pdf`)
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Could not download the receipt.')
    } finally {
      setDownloading(null)
    }
  }

  const selectedRow = selectedTx ? rows.find((row) => row.tx.id === selectedTx.id) : undefined
  const detailDestination = selectedRow?.destination || selectedTx?.memo || titleCase(selectedTx?.type || '')
  const detailType = selectedRow?.destinationType || 'Other'
  const detailStatus = selectedTx ? txStatusLabel(selectedTx.status) : { tone: 'neutral', label: '' }

  const mobileGroups = useMemo(() => {
    const groups = new Map<string, Row[]>()
    filtered.slice(0, 24).forEach((row) => {
      const d = new Date(row.tx.created_at)
      const key = Number.isNaN(d.getTime())
        ? 'Recent'
        : d.toLocaleDateString('en-US', { month: 'long' })
      if (!groups.has(key)) groups.set(key, [])
      groups.get(key)!.push(row)
    })
    return Array.from(groups.entries())
  }, [filtered])

  return (
    <>
      <div className="c-activity-mobile">
        <div className="cam-search-row">
          <label className="cam-search">
            <IconSearch size={16} />
            <input
              type="search"
              value={search}
              placeholder="Search"
              onChange={(e) => setSearch(e.target.value)}
            />
          </label>
          <button type="button" className="cam-export" onClick={() => void exportStatement()} disabled={exporting}>
            <IconDownload size={15} /> {exporting ? 'Exporting…' : 'Export'}
          </button>
        </div>

        <div className="cam-filters">
          {[
            { key: 'all', label: 'All' },
            { key: 'wallet', label: 'Wallets' },
            { key: 'beneficiary', label: 'Transfer' },
          ].map((tab) => (
            <button
              key={tab.key}
              type="button"
              className={filter === tab.key ? 'active' : ''}
              onClick={() => setFilter(tab.key)}
            >
              {tab.label}
            </button>
          ))}
        </div>

        {loading ? (
          <div className="adm-loading inline">
            <span className="adm-spinner" /> Loading transactions…
          </div>
        ) : mobileGroups.length === 0 ? (
          <div className="adm-empty">No transactions found.</div>
        ) : (
          mobileGroups.map(([month, monthRows]) => (
            <section key={month} className="cam-group">
              <div className="cam-month">
                <span>{month}</span>
                <i />
              </div>
              {monthRows.map((row) => {
                const status = txStatusLabel(row.tx.status)
                return (
                  <button
                    key={row.tx.id}
                    type="button"
                    className="cam-tx"
                    onClick={() => openTx(row)}
                  >
                    <span className={`cam-icon tone-${row.tone}`}>
                      <RowIcon row={row} size={17} />
                    </span>
                    <span className="cam-tx-text">
                      <strong>{row.destination}</strong>
                      <em>{new Date(row.tx.created_at).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}</em>
                    </span>
                    <span className="cam-tx-right">
                      <strong className={row.income ? 'in' : 'out'}>
                        {row.income ? '' : '-'}
                        {koboToNaira(row.tx.amount_kobo)}
                      </strong>
                      <em className={`cam-status ${status.tone}`}>{status.label}</em>
                    </span>
                  </button>
                )
              })}
            </section>
          ))
        )}
      </div>

      <div className="c-activity-desktop">
        <div className="c-page">
          <div className="c-page-head">
        <div>
          <h1>Transactions</h1>
          <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Transactions' }]} />
        </div>
        <button type="button" className="adm-btn primary" onClick={() => void exportStatement()} disabled={exporting}>
          <IconDownload size={16} /> {exporting ? 'Exporting…' : 'Export Statement PDF'}
        </button>
      </div>

      {error ? <div className="adm-alert danger">{error}</div> : null}

      <section className="c-panel">
        <div className="c-panel-head">
          <h2>Transaction &amp; Splits History</h2>
          <div className="c-panel-tools">
            <SearchBox value={search} onChange={setSearch} placeholder="Search" />
            <FilterTabs
              tabs={[
                { key: 'all', label: 'All' },
                { key: 'wallet', label: 'Wallet' },
                { key: 'beneficiary', label: 'Beneficiary' },
                { key: 'runs', label: 'Split runs' },
              ]}
              value={filter}
              onChange={setFilter}
            />
          </div>
        </div>

        {loading ? (
          <div className="adm-loading inline">
            <span className="adm-spinner" /> Loading transactions…
          </div>
        ) : filter === 'runs' ? (
          runs.length === 0 ? (
            <div className="adm-empty">No split runs yet. Run a split manually or wait for automatic salary processing.</div>
          ) : (
            <div className="c-table-wrap">
              <table className="c-table">
                <thead>
                  <tr>
                    <th>Run</th>
                    <th>Date</th>
                    <th>Salary</th>
                    <th>Allocated</th>
                    <th>Remainder</th>
                    <th>Status</th>
                    <th className="right">Action</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map((run) => {
                    const status = txStatusLabel(run.status)
                    return (
                      <tr key={run.id}>
                        <td className="adm-mono">{run.id.slice(0, 8)}</td>
                        <td>{dateTimeRows(run.created_at)}</td>
                        <td className="adm-strong">{koboToNaira(run.total_kobo)}</td>
                        <td className="adm-strong">{koboToNaira(run.allocated_kobo)}</td>
                        <td>{koboToNaira(run.remainder_kobo)}</td>
                        <td>
                          <Pill tone={status.tone}>{status.label}</Pill>
                        </td>
                        <td className="right">
                          <button type="button" className="adm-eye" aria-label="View split run" onClick={() => void openRun(run)}>
                            <IconChevronRight size={16} />
                          </button>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )
        ) : visible.length === 0 ? (
          <div className="adm-empty">No transactions found. Try a different search or filter.</div>
        ) : (
          <div className="c-table-wrap">
            <table className="c-table tx-table">
              <thead>
                <tr>
                  <th className="check-col">
                    <input
                      type="checkbox"
                      aria-label="Select all rows"
                      checked={visible.length > 0 && visible.every((row) => selected.has(row.tx.id))}
                      onChange={toggleAll}
                    />
                  </th>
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
                  return (
                    <tr key={row.tx.id} className="clickable" onClick={() => openTx(row)}>
                      <td className="check-col" onClick={(e) => e.stopPropagation()}>
                        <input
                          type="checkbox"
                          aria-label={`Select ${row.reference}`}
                          checked={selected.has(row.tx.id)}
                          onChange={() => toggleRow(row.tx.id)}
                        />
                      </td>
                      <td className="adm-mono">{row.reference}</td>
                      <td>
                        <span className={`c-dest-icon tone-${row.tone}`}>
                          <RowIcon row={row} size={12} />
                        </span>
                        {row.destination}
                      </td>
                      <td>
                        <span className="adm-cat-pill">{row.category}</span>
                      </td>
                      <td>{dateTimeRows(row.tx.created_at)}</td>
                      <td>
                        <Pill tone={status.tone}>{status.label}</Pill>
                      </td>
                      <td className={`right c-amount ${row.income ? 'in' : 'out'}`}>
                        {row.income ? '' : '-'}
                        {koboToNaira(row.tx.amount_kobo)}
                      </td>
                      <td className="right">
                        <span className="adm-row-chev">
                          <IconChevronRight size={16} />
                        </span>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}

        {filter !== 'runs' ? (
          <div className="c-panel-foot">
            <span>
              Showing {visible.length} of {filtered.length} activity entries
              {selected.size > 0 ? ` · ${selected.size} selected` : ''}
            </span>
            <Pagination page={safePage} pageCount={pageCount} onChange={setPage} />
          </div>
        ) : null}
      </section>
      </div>
    </div>

      {selectedTx ? (
        <div className="adm-modal-backdrop" role="presentation" onMouseDown={closeTx}>
          <div
            className="adm-modal c-tx-modal"
            role="dialog"
            aria-modal="true"
            aria-label="Transaction details"
            onMouseDown={(e) => e.stopPropagation()}
          >
            <div className="adm-modal-head">
              <h2>{receiptView ? 'Payment Receipt' : 'Transaction Details'}</h2>
              <button type="button" className="adm-icon-btn" aria-label="Close" onClick={closeTx}>
                <IconClose size={16} />
              </button>
            </div>
            <div className="c-tx-modal-body">
              {actionError ? <div className="adm-alert danger">{actionError}</div> : null}
              {receiptView ? (
                <div className="c-receipt">
                  <div className="c-receipt-top">
                    <div>
                      <strong>PaySplit</strong>
                      <span>Payment Receipt</span>
                    </div>
                    <em className={`c-receipt-badge ${detailStatus.tone}`}>{detailStatus.label}</em>
                  </div>
                  <div className="c-receipt-amount">
                    <span>Amount Paid</span>
                    <strong>{koboToNaira(selectedTx.amount_kobo)}</strong>
                    <small>{formatTimestamp(selectedTx.created_at)}</small>
                  </div>
                  <div className="c-receipt-rows">
                    <div>
                      <span>Receipt number</span>
                      <strong>{selectedTx.reference || selectedTx.id}</strong>
                    </div>
                    <div>
                      <span>Paid by</span>
                      <strong>{user?.full_name || user?.email || '—'}</strong>
                    </div>
                    <div>
                      <span>Paid to</span>
                      <strong>{detailDestination}</strong>
                    </div>
                    <div>
                      <span>Type</span>
                      <strong>{detailType}</strong>
                    </div>
                    <div>
                      <span>Fee</span>
                      <strong>{koboToNaira(selectedTx.fee_kobo ?? 0)}</strong>
                    </div>
                    {selectedTx.memo ? (
                      <div>
                        <span>Description</span>
                        <strong>{selectedTx.memo}</strong>
                      </div>
                    ) : null}
                  </div>
                  <p className="c-receipt-note">Generated from PaySplit ledger entries. Keep it for your records.</p>
                </div>
              ) : (
                <>
                  <div className="c-tx-amount-box">
                    <span>{selectedRow?.income ? 'Total Received Amount' : 'Total Disbursed Amount'}</span>
                    <strong>{koboToNaira(selectedTx.amount_kobo)}</strong>
                    <Pill tone={detailStatus.tone}>{detailStatus.label}</Pill>
                  </div>
                  <div className="c-tx-kv">
                    <div>
                      <span>Recipient / Destination</span>
                      <strong>{detailDestination}</strong>
                    </div>
                    <div>
                      <span>Destination Type</span>
                      <strong>{detailType}</strong>
                    </div>
                    <div>
                      <span>Timestamp</span>
                      <strong>{formatTimestamp(selectedTx.created_at)}</strong>
                    </div>
                    <div>
                      <span>Settlement Reference</span>
                      <strong>Ref: {selectedTx.reference || '—'}</strong>
                    </div>
                    {selectedTx.provider_ref ? (
                      <div>
                        <span>Provider Reference</span>
                        <strong>{selectedTx.provider_ref}</strong>
                      </div>
                    ) : null}
                    <div>
                      <span>Fee</span>
                      <strong>{koboToNaira(selectedTx.fee_kobo ?? 0)}</strong>
                    </div>
                    {selectedTx.failure_reason ? (
                      <div>
                        <span>Failure Reason</span>
                        <strong>{selectedTx.failure_reason}</strong>
                      </div>
                    ) : null}
                  </div>
                </>
              )}
            </div>
            <div className="c-tx-modal-foot">
              {receiptView ? (
                <button type="button" className="adm-btn secondary sm" onClick={() => setReceiptView(false)}>
                  Back to details
                </button>
              ) : (
                <button type="button" className="adm-btn secondary sm" onClick={() => setReceiptView(true)}>
                  <IconReceipt size={15} /> View receipt
                </button>
              )}
              <button
                type="button"
                className="adm-btn primary sm"
                onClick={() => void downloadReceipt(selectedTx)}
                disabled={downloading === 'receipt' || selectedTx.status !== 'success'}
              >
                <IconDownload size={15} /> {downloading === 'receipt' ? 'Exporting…' : 'Download PDF'}
              </button>
            </div>
            {selectedTx.status !== 'success' ? (
              <p className="c-receipt-hint">A PDF receipt is available for successful transactions only.</p>
            ) : null}
          </div>
        </div>
      ) : null}

      {selectedRun ? (
        <div className="adm-modal-backdrop" role="presentation" onMouseDown={() => setSelectedRun(null)}>
          <div
            className="adm-modal c-run-modal"
            role="dialog"
            aria-modal="true"
            aria-label="Split run details"
            onMouseDown={(e) => e.stopPropagation()}
          >
            <div className="adm-modal-head">
              <h2>Split run · {dateTimeRows(selectedRun.created_at)}</h2>
              <button type="button" className="adm-icon-btn" aria-label="Close" onClick={() => setSelectedRun(null)}>
                <IconClose size={16} />
              </button>
            </div>
            <div className="c-tx-modal-body">
              <div className="c-run-stats">
                <div>
                  <span>Status</span>
                  <Pill tone={txStatusLabel(selectedRun.status).tone}>{txStatusLabel(selectedRun.status).label}</Pill>
                </div>
                <div>
                  <span>Salary</span>
                  <strong>{koboToNaira(selectedRun.total_kobo)}</strong>
                </div>
                <div>
                  <span>Allocated</span>
                  <strong>{koboToNaira(selectedRun.allocated_kobo)}</strong>
                </div>
                <div>
                  <span>Remainder</span>
                  <strong>{koboToNaira(selectedRun.remainder_kobo)}</strong>
                </div>
              </div>
              <h3 className="c-run-sub">Allocations</h3>
              {selectedRun.allocations.length === 0 ? (
                <p className="adm-muted">No allocations in this run.</p>
              ) : (
                <div className="c-alloc-list">
                  {selectedRun.allocations.map((allocation) => (
                    <div className="c-alloc-row" key={allocation.id}>
                      <div>
                        <strong>{allocation.name || '—'}</strong>
                        <span>
                          {titleCase(allocation.destination)}
                          {allocation.skip_reason ? ` · ${titleCase(allocation.skip_reason)}` : ''}
                        </span>
                      </div>
                      <div className="c-alloc-side">
                        <strong>{koboToNaira(allocation.amount_kobo)}</strong>
                        <span>of {koboToNaira(allocation.requested_kobo)}</span>
                        <Pill tone={txStatusLabel(allocation.status).tone}>{txStatusLabel(allocation.status).label}</Pill>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>
      ) : null}
    </>
  )
}
