import { useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api } from '../api'
import { useLiveEvent } from '../live'
import type { SplitRun, SplitRunSummary, Transaction } from '../types'
import { MobileShell } from '../components/MobileShell'
import { StatusBadge, formatDate, formatDateTime, koboToNaira, titleCase } from '../ui'

type Tab = 'transactions' | 'runs'
type DownloadKey = 'csv' | 'pdf' | 'receipt' | null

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

export function ActivityPage() {
  const [params, setParams] = useSearchParams()
  const [tab, setTab] = useState<Tab>('transactions')
  const [transactions, setTransactions] = useState<Transaction[]>([])
  const [runs, setRuns] = useState<SplitRunSummary[]>([])
  const [selectedRun, setSelectedRun] = useState<SplitRun | null>(null)
  const [selectedTx, setSelectedTx] = useState<Transaction | null>(null)
  const [type, setType] = useState('')
  const [status, setStatus] = useState('')
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(true)
  const [downloading, setDownloading] = useState<DownloadKey>(null)
  const [error, setError] = useState('')
  const [actionError, setActionError] = useState('')

  async function refresh() {
    try {
      const [txRes, runsRes] = await Promise.all([api.transactions({ limit: 100 }), api.splitHistory()])
      setTransactions(txRes.transactions)
      setRuns(runsRes.runs)
      setError('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load activity.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void refresh()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useLiveEvent((event) => {
    void refresh()
    const runId = selectedRun?.id
    if (runId && (event.payload as { run_id?: string }).run_id === runId) {
      void api
        .splitRun(runId)
        .then((res) => setSelectedRun(res.run))
        .catch(() => undefined)
    }
  }, 'money.updated')

  useEffect(() => {
    const runId = params.get('run')
    if (!runId) {
      setSelectedRun(null)
      return
    }
    api
      .splitRun(runId)
      .then((res) => setSelectedRun(res.run))
      .catch(() => setSelectedRun(null))
  }, [params])

  async function openRun(run: SplitRunSummary) {
    setActionError('')
    try {
      const res = await api.splitRun(run.id)
      setSelectedRun(res.run)
      const next = new URLSearchParams(params)
      next.set('run', run.id)
      setParams(next)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the split run.')
    }
  }

  function closeRun() {
    const next = new URLSearchParams(params)
    next.delete('run')
    setParams(next)
    setSelectedRun(null)
  }

  async function exportStatement(format: 'csv' | 'pdf') {
    setActionError('')
    setDownloading(format)
    try {
      const blob = await api.exportStatement(format)
      triggerDownload(blob, `paysplit-statement-${new Date().toISOString().slice(0, 10)}.${format}`)
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'Could not export the statement.')
    } finally {
      setDownloading(null)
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

  const needle = search.trim().toLowerCase()
  const filteredTx = transactions.filter(
    (tx) =>
      (!type || tx.type === type) &&
      (!status || tx.status === status) &&
      (!needle ||
        tx.memo.toLowerCase().includes(needle) ||
        tx.reference.toLowerCase().includes(needle) ||
        (tx.provider_ref ?? '').toLowerCase().includes(needle)),
  )
  const txTypes = [...new Set(transactions.map((tx) => tx.type))].sort()

  const sheetNode = selectedRun ? (
    <div className="m-sheet-backdrop" role="presentation" onMouseDown={closeRun}>
      <div className="m-sheet" role="dialog" aria-modal="true" aria-label="Split run details" onMouseDown={(e) => e.stopPropagation()}>
        <div className="m-sheet-head">
          <div>
            <div className="eyebrow">Split run</div>
            <h2>{formatDateTime(selectedRun.created_at)}</h2>
          </div>
          <button type="button" className="m-sheet-close" aria-label="Close" onClick={closeRun}>
            ×
          </button>
        </div>
        <div className="mn-detail-grid">
          <div>
            <span>Status</span>
            <StatusBadge status={selectedRun.status} />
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
        <h3 className="mn-sheet-sub">Allocations</h3>
        {selectedRun.allocations.length === 0 ? (
          <p className="wl-empty">No allocations in this run.</p>
        ) : (
          <div className="mn-allocation-list">
            {selectedRun.allocations.map((allocation) => (
              <div className="mn-allocation-row" key={allocation.id}>
                <div className="mn-allocation-main">
                  <strong>{allocation.name || '—'}</strong>
                  <span>
                    {titleCase(allocation.destination)}
                    {allocation.skip_reason ? ` · ${titleCase(allocation.skip_reason)}` : ''}
                  </span>
                </div>
                <div className="mn-allocation-side">
                  <strong>{koboToNaira(allocation.amount_kobo)}</strong>
                  <span>of {koboToNaira(allocation.requested_kobo)}</span>
                  <StatusBadge status={allocation.status} />
                </div>
              </div>
            ))}
          </div>
        )}
        <div className="m-sheet-actions">
          <button type="button" className="m-btn-ghost" onClick={closeRun}>
            Close
          </button>
        </div>
      </div>
    </div>
  ) : selectedTx ? (
    <div className="m-sheet-backdrop" role="presentation" onMouseDown={() => setSelectedTx(null)}>
      <div className="m-sheet" role="dialog" aria-modal="true" aria-label="Transaction details" onMouseDown={(e) => e.stopPropagation()}>
        <div className="m-sheet-head">
          <div>
            <div className="eyebrow">Transaction</div>
            <h2>{titleCase(selectedTx.type)}</h2>
          </div>
          <button type="button" className="m-sheet-close" aria-label="Close" onClick={() => setSelectedTx(null)}>
            ×
          </button>
        </div>
        {actionError ? <div className="pf-banner error">{actionError}</div> : null}
        <div className="mn-detail-grid">
          <div>
            <span>Amount</span>
            <strong>{koboToNaira(selectedTx.amount_kobo)}</strong>
          </div>
          <div>
            <span>Status</span>
            <StatusBadge status={selectedTx.status} />
          </div>
          <div>
            <span>Date</span>
            <span>{formatDateTime(selectedTx.created_at)}</span>
          </div>
          <div>
            <span>Reference</span>
            <span className="mono break">{selectedTx.reference || '—'}</span>
          </div>
          {selectedTx.provider_ref ? (
            <div>
              <span>Provider reference</span>
              <span className="mono break">{selectedTx.provider_ref}</span>
            </div>
          ) : null}
          <div>
            <span>Fee</span>
            <span>{koboToNaira(selectedTx.fee_kobo ?? 0)}</span>
          </div>
        </div>
        <p className="m-soft-note mn-tx-memo">{selectedTx.memo || 'No memo provided.'}</p>
        {selectedTx.failure_reason ? (
          <p className="m-soft-note mn-tx-memo">Reason: {selectedTx.failure_reason}</p>
        ) : null}
        <div className="m-sheet-actions">
          <button
            type="button"
            className="m-btn-primary"
            onClick={() => void downloadReceipt(selectedTx)}
            disabled={selectedTx.status !== 'success' || (downloading !== null && downloading !== 'receipt')}
          >
            {downloading === 'receipt'
              ? 'Preparing…'
              : selectedTx.status === 'success'
                ? 'Download Receipt'
                : 'Receipt Unavailable'}
          </button>
          <button type="button" className="m-btn-ghost" onClick={() => setSelectedTx(null)}>
            Close
          </button>
        </div>
      </div>
    </div>
  ) : undefined

  if (loading) {
    return (
      <MobileShell title="Activity" tabbar>
        <div className="pf-empty">Loading activity…</div>
      </MobileShell>
    )
  }

  return (
    <MobileShell title="Activity" tabbar overlay={sheetNode}>
      {error ? <div className="pf-banner error">{error}</div> : null}
      {actionError && !selectedTx ? <div className="pf-banner error">{actionError}</div> : null}

      <div className="mn-export-row">
        <button
          type="button"
          className="mn-ghost-btn"
          onClick={() => void exportStatement('csv')}
          disabled={downloading !== null && downloading !== 'csv'}
        >
          {downloading === 'csv' ? 'Exporting…' : 'Statement CSV'}
        </button>
        <button
          type="button"
          className="mn-ghost-btn"
          onClick={() => void exportStatement('pdf')}
          disabled={downloading !== null && downloading !== 'pdf'}
        >
          {downloading === 'pdf' ? 'Exporting…' : 'Statement PDF'}
        </button>
      </div>

      <div className="tabs mn-tabs">
        <button className={tab === 'transactions' ? 'active' : ''} onClick={() => setTab('transactions')}>
          Transactions
        </button>
        <button className={tab === 'runs' ? 'active' : ''} onClick={() => setTab('runs')}>
          Split runs
        </button>
      </div>

      {tab === 'transactions' ? (
        <>
          <div className="mn-filter-row">
            <label className="pf-field">
              <span>Search</span>
              <input
                type="search"
                value={search}
                placeholder="Reference or description"
                onChange={(e) => setSearch(e.target.value)}
              />
            </label>
            <label className="pf-field">
              <span>Type</span>
              <select value={type} onChange={(e) => setType(e.target.value)}>
                <option value="">All types</option>
                {txTypes.map((item) => (
                  <option key={item} value={item}>
                    {titleCase(item)}
                  </option>
                ))}
              </select>
            </label>
            <label className="pf-field">
              <span>Status</span>
              <select value={status} onChange={(e) => setStatus(e.target.value)}>
                <option value="">All statuses</option>
                <option value="success">Success</option>
                <option value="pending">Pending</option>
                <option value="failed">Failed</option>
                <option value="skipped">Skipped</option>
              </select>
            </label>
          </div>

          {filteredTx.length === 0 ? (
            <div className="pf-empty">
              <p>No matching transactions. Try a different filter or wait for your first payday.</p>
            </div>
          ) : (
            <div className="mn-list">
              {filteredTx.map((tx) => (
                <button
                  type="button"
                  className="mn-row"
                  key={tx.id}
                  onClick={() => {
                    setActionError('')
                    setSelectedTx(tx)
                  }}
                >
                  <span className="mn-row-main">
                    <strong>{titleCase(tx.type)}</strong>
                    <span>{tx.memo || tx.reference || '—'}</span>
                    <em>{formatDate(tx.created_at)}</em>
                  </span>
                  <span className="mn-row-side">
                    <strong>{koboToNaira(tx.amount_kobo)}</strong>
                    <StatusBadge status={tx.status} />
                  </span>
                </button>
              ))}
            </div>
          )}
        </>
      ) : runs.length === 0 ? (
        <div className="pf-empty">
          <p>No split runs yet. Run a split manually or wait for automatic salary processing.</p>
        </div>
      ) : (
        <div className="mn-list">
          {runs.map((run) => (
            <button type="button" className="mn-row" key={run.id} onClick={() => void openRun(run)}>
              <span className="mn-row-main">
                <strong>Run {run.id.slice(0, 8)}</strong>
                <span>{formatDate(run.created_at)}</span>
                <em>
                  Salary {koboToNaira(run.total_kobo)} · Left {koboToNaira(run.remainder_kobo)}
                </em>
              </span>
              <span className="mn-row-side">
                <strong>{koboToNaira(run.allocated_kobo)}</strong>
                <StatusBadge status={run.status} />
              </span>
            </button>
          ))}
        </div>
      )}
    </MobileShell>
  )
}
